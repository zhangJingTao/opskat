package connpool

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/apache/rocketmq-client-go/v2"
	"github.com/apache/rocketmq-client-go/v2/admin"
	"github.com/apache/rocketmq-client-go/v2/consumer"
	"github.com/apache/rocketmq-client-go/v2/primitive"
	"github.com/apache/rocketmq-client-go/v2/producer"
	"github.com/cago-frame/cago/pkg/logger"
	"go.uber.org/zap"

	"github.com/opskat/opskat/internal/assetconn"
	"github.com/opskat/opskat/internal/model/entity/asset_entity"
	"github.com/opskat/opskat/internal/sshpool"
)

const (
	defaultRocketMQClientTTL = 10 * time.Minute
	defaultRocketMQMaxCached = 16
)

// rocketmqEntry 缓存 admin / producer / pull consumer 三件套;
// SSH 隧道模式下额外持有 tunnelNsResolver,entry 关闭时必须 Close 释放本地端口转发。
// RocketMQ Go SDK v2.1.2 不支持 TLS / 代理:cfg.TLS / cfg.Proxy / cfg.ProxyChain
// 在 SDK 层被静默忽略。SSH 隧道走自定义 NsResolver + 本地端口转发。
type rocketmqEntry struct {
	assetID     int64
	fingerprint string
	admin       admin.Admin
	producer    rocketmq.Producer
	producerErr error
	pull        rocketmq.PullConsumer
	pullErr     error
	resolver    *tunnelNsResolver
	lastUsed    time.Time
	refs        int
	closing     bool
}

type RocketMQClientManager struct {
	sshPool *sshpool.Pool
	ttl     time.Duration
	max     int
	mu      sync.Mutex
	clients map[string]*rocketmqEntry
}

func NewRocketMQClientManager(sshPool *sshpool.Pool) *RocketMQClientManager {
	return &RocketMQClientManager{
		sshPool: sshPool,
		ttl:     defaultRocketMQClientTTL,
		max:     defaultRocketMQMaxCached,
		clients: make(map[string]*rocketmqEntry),
	}
}

func (m *RocketMQClientManager) withLocked(ctx context.Context, asset *asset_entity.Asset, cfg *asset_entity.RocketMQConfig, password string) (*rocketmqEntry, func(), error) {
	fingerprint := RocketMQConfigFingerprint(asset, cfg)
	key := fmt.Sprintf("%d:%s", asset.ID, fingerprint)
	now := time.Now()

	m.mu.Lock()
	m.closeStaleLocked(asset.ID, fingerprint, now)
	if entry := m.clients[key]; entry != nil {
		entry.lastUsed = now
		entry.refs++
		m.mu.Unlock()
		return entry, m.releaser(entry), nil
	}
	m.mu.Unlock()

	// 在 admin 拨号前先构造 resolver —— 隧道模式下,resolver 启动本地 listener 并
	// 由 admin / producer / pull consumer 共享,避免每条客户端各开一组端口。
	resolver, err := resolveRocketMQNsResolver(asset, cfg, m.sshPool)
	if err != nil {
		return nil, nil, err
	}

	a, err := dialRocketMQAdmin(ctx, cfg, password, resolver)
	if err != nil {
		if resolver != nil {
			_ = resolver.Close()
		}
		return nil, nil, err
	}

	m.mu.Lock()
	if entry := m.clients[key]; entry != nil {
		entry.lastUsed = now
		entry.refs++
		m.mu.Unlock()
		_ = a.Close()
		if resolver != nil {
			_ = resolver.Close()
		}
		return entry, m.releaser(entry), nil
	}
	entry := &rocketmqEntry{
		assetID:     asset.ID,
		fingerprint: fingerprint,
		admin:       a,
		resolver:    resolver,
		lastUsed:    now,
		refs:        1,
	}
	m.clients[key] = entry
	m.evictOverflowLocked()
	m.mu.Unlock()
	return entry, m.releaser(entry), nil
}

func (m *RocketMQClientManager) AcquireAdmin(ctx context.Context, asset *asset_entity.Asset, cfg *asset_entity.RocketMQConfig, password string) (admin.Admin, func(), error) {
	entry, release, err := m.withLocked(ctx, asset, cfg, password)
	if err != nil {
		return nil, nil, err
	}
	return entry.admin, release, nil
}

// AcquireProducer 借出(必要时懒构造)producer;调用方必须调用返回的 release。
// 同 entry 内 admin 与 producer 共存;producer 构造失败会缓存 producerErr,
func (m *RocketMQClientManager) AcquireProducer(ctx context.Context, asset *asset_entity.Asset, cfg *asset_entity.RocketMQConfig, password string) (rocketmq.Producer, func(), error) {
	entry, release, err := m.withLocked(ctx, asset, cfg, password)
	if err != nil {
		return nil, nil, err
	}
	m.mu.Lock()
	if entry.producer == nil && entry.producerErr == nil {
		p, perr := buildRocketMQProducer(cfg, password, entry.resolver)
		if perr != nil {
			entry.producerErr = perr
		} else {
			entry.producer = p
		}
	}
	producer := entry.producer
	perr := entry.producerErr
	m.mu.Unlock()
	if perr != nil {
		release()
		return nil, nil, perr
	}
	return producer, release, nil
}

// AcquirePullConsumer 借出(必要时懒构造)pull consumer 用于按 offset 浏览消息。
func (m *RocketMQClientManager) AcquirePullConsumer(ctx context.Context, asset *asset_entity.Asset, cfg *asset_entity.RocketMQConfig, password string) (rocketmq.PullConsumer, func(), error) {
	entry, release, err := m.withLocked(ctx, asset, cfg, password)
	if err != nil {
		return nil, nil, err
	}
	m.mu.Lock()
	if entry.pull == nil && entry.pullErr == nil {
		pc, perr := buildRocketMQPullConsumer(ctx, cfg, password, entry.resolver)
		if perr != nil {
			entry.pullErr = perr
		} else {
			entry.pull = pc
		}
	}
	pc := entry.pull
	perr := entry.pullErr
	m.mu.Unlock()
	if perr != nil {
		release()
		return nil, nil, perr
	}
	return pc, release, nil
}

func (m *RocketMQClientManager) releaser(entry *rocketmqEntry) func() {
	return func() {
		m.mu.Lock()
		entry.refs--
		shouldClose := entry.closing && entry.refs == 0
		m.mu.Unlock()
		if shouldClose {
			m.closeEntry(entry)
		}
	}
}

func (m *RocketMQClientManager) CloseAsset(assetID int64) {
	m.mu.Lock()
	var toClose []*rocketmqEntry
	for key, entry := range m.clients {
		if entry.assetID == assetID {
			entry.closing = true
			delete(m.clients, key)
			if entry.refs == 0 {
				toClose = append(toClose, entry)
			}
		}
	}
	m.mu.Unlock()
	for _, e := range toClose {
		m.closeEntry(e)
	}
}

func (m *RocketMQClientManager) Close() {
	m.mu.Lock()
	var toClose []*rocketmqEntry
	for key, entry := range m.clients {
		entry.closing = true
		delete(m.clients, key)
		if entry.refs == 0 {
			toClose = append(toClose, entry)
		}
	}
	m.mu.Unlock()
	for _, e := range toClose {
		m.closeEntry(e)
	}
}

func (m *RocketMQClientManager) closeEntry(e *rocketmqEntry) {
	if e.pull != nil {
		if err := e.pull.Shutdown(); err != nil {
			logger.Default().Warn("close rocketmq pull consumer", zap.Error(err))
		}
	}
	if e.producer != nil {
		if err := e.producer.Shutdown(); err != nil {
			logger.Default().Warn("close rocketmq producer", zap.Error(err))
		}
	}
	if err := e.admin.Close(); err != nil {
		logger.Default().Warn("close rocketmq admin", zap.Error(err))
	}
	if e.resolver != nil {
		if err := e.resolver.Close(); err != nil {
			logger.Default().Warn("close rocketmq tunnel resolver", zap.Error(err))
		}
	}
}

func (m *RocketMQClientManager) closeStaleLocked(assetID int64, fingerprint string, now time.Time) {
	for key, entry := range m.clients {
		if now.Sub(entry.lastUsed) > m.ttl || (entry.assetID == assetID && entry.fingerprint != fingerprint) {
			entry.closing = true
			delete(m.clients, key)
			if entry.refs == 0 {
				m.closeEntry(entry)
			}
		}
	}
}

func (m *RocketMQClientManager) evictOverflowLocked() {
	for len(m.clients) > m.max {
		var oldestKey string
		var oldestEntry *rocketmqEntry
		for key, entry := range m.clients {
			if oldestEntry == nil || entry.lastUsed.Before(oldestEntry.lastUsed) {
				oldestKey = key
				oldestEntry = entry
			}
		}
		if oldestEntry == nil {
			return
		}
		oldestEntry.closing = true
		delete(m.clients, oldestKey)
		if oldestEntry.refs == 0 {
			m.closeEntry(oldestEntry)
		}
	}
}

func init() {
	assetconn.RegisterInvalidator("rocketmq", func(_ context.Context, assetID int64) error {
		InvalidateRocketMQ(assetID)
		return nil
	})
}

var globalRocketMQPool = NewRocketMQClientManager(nil)

// InvalidateRocketMQ 资产更新/删除时,强制清理缓存的 entry。
func InvalidateRocketMQ(assetID int64) {
	globalRocketMQPool.CloseAsset(assetID)
}

// DialRocketMQAdmin 单次拨号入口,用于测试连接 / 不需要复用的场景。
// 内部按需构造 resolver,失败时由本函数关闭。
func DialRocketMQAdmin(ctx context.Context, asset *asset_entity.Asset, cfg *asset_entity.RocketMQConfig, password string, sshPool *sshpool.Pool) (admin.Admin, error) {
	resolver, err := resolveRocketMQNsResolver(asset, cfg, sshPool)
	if err != nil {
		return nil, err
	}
	if resolver != nil {
		defer func() { _ = resolver.Close() }()
	}
	return dialRocketMQAdmin(ctx, cfg, password, resolver)
}

// dialRocketMQAdmin 复用 caller 已经持有的 resolver(避免在池里给 admin/producer/
// pull consumer 各开一组 listener)。
func dialRocketMQAdmin(ctx context.Context, cfg *asset_entity.RocketMQConfig, password string, resolver *tunnelNsResolver) (admin.Admin, error) {
	opts, err := buildRocketMQAdminOpts(cfg, password, resolver)
	if err != nil {
		return nil, err
	}
	a, err := admin.NewAdmin(opts...)
	if err != nil {
		return nil, fmt.Errorf("创建 RocketMQ admin 失败: %w", err)
	}
	probeCtx, cancel := context.WithTimeout(ctx, rocketMQProbeTimeout(cfg))
	defer cancel()
	if _, err := a.FetchAllTopicList(probeCtx); err != nil {
		_ = a.Close()
		return nil, fmt.Errorf("rocketmq 探测失败: %w", err)
	}
	return a, nil
}

func rocketMQProbeTimeout(cfg *asset_entity.RocketMQConfig) time.Duration {
	if cfg != nil && cfg.RequestTimeoutSeconds > 0 {
		return time.Duration(cfg.RequestTimeoutSeconds) * time.Second
	}
	return 10 * time.Second
}

// resolveRocketMQNsResolver 在隧道开启时返回已启动的 tunnelNsResolver,否则返回 nil。
// SDK 在没有自定义 resolver 的情况下会走静态 NameServer,因此非隧道场景不需要
// passthrough 包装。Tunnel 由 asset.SSHTunnelID 或 cfg.SSHAssetID 决定
// (后者兼容历史字段)。
// 配置了隧道就必须走隧道:sshPool 缺失或 listener 启动失败都返回 error,
// 让连接创建失败,而不是退回明文直连真实 nameserver。
func resolveRocketMQNsResolver(asset *asset_entity.Asset, cfg *asset_entity.RocketMQConfig, sshPool *sshpool.Pool) (*tunnelNsResolver, error) {
	tunnelID := int64(0)
	if asset != nil {
		tunnelID = asset.SSHTunnelID
	}
	if tunnelID == 0 {
		tunnelID = cfg.SSHAssetID
	}
	if tunnelID == 0 {
		return nil, nil
	}
	if sshPool == nil {
		return nil, fmt.Errorf("rocketmq 资产配置了 SSH 隧道 (asset %d) 但 ssh 连接池不可用", tunnelID)
	}
	r, err := newTunnelNsResolver(tunnelID, cfg.NameServers, sshPool)
	if err != nil {
		return nil, fmt.Errorf("rocketmq ssh 隧道本地端口转发启动失败: %w", err)
	}
	return r, nil
}

// buildRocketMQAdminOpts 组装 admin 选项:resolver、namespace、ACL 凭据。
// RocketMQ Go SDK v2.1.2 不支持 TLS / 代理:cfg.TLS / cfg.Proxy / cfg.ProxyChain
// 在此被有意忽略(SDK 层没有对应 option)。隧道通过自定义 NsResolver 表达。
func buildRocketMQAdminOpts(cfg *asset_entity.RocketMQConfig, password string, resolver *tunnelNsResolver) ([]admin.AdminOption, error) {
	if _, err := primitive.NewNamesrvAddr(cfg.NameServers...); err != nil {
		return nil, fmt.Errorf("解析 RocketMQ nameserver 失败: %w", err)
	}
	var opts []admin.AdminOption
	if resolver != nil {
		opts = append(opts, admin.WithResolver(resolver))
	}
	if strings.TrimSpace(cfg.Namespace) != "" {
		opts = append(opts, admin.WithNamespace(cfg.Namespace))
	}
	if cfg.AclEnabled && cfg.AccessKey != "" {
		opts = append(opts, admin.WithCredentials(primitive.Credentials{
			AccessKey: cfg.AccessKey,
			SecretKey: password,
		}))
	}
	return opts, nil
}

func buildRocketMQProducer(cfg *asset_entity.RocketMQConfig, password string, resolver *tunnelNsResolver) (rocketmq.Producer, error) {
	addrs, err := primitive.NewNamesrvAddr(cfg.NameServers...)
	if err != nil {
		return nil, fmt.Errorf("解析 RocketMQ nameserver 失败: %w", err)
	}
	opts := []producer.Option{
		producer.WithNameServer(addrs),
		producer.WithInstanceName(resolveRocketMQClientID(cfg)),
	}
	if resolver != nil {
		opts = append(opts, producer.WithNsResolver(resolver))
	}
	if strings.TrimSpace(cfg.GroupName) != "" {
		// producer 不消费,GroupName 仅作为 producer instance 标识。
		opts = append(opts, producer.WithGroupName(cfg.GroupName))
	}
	if strings.TrimSpace(cfg.Namespace) != "" {
		opts = append(opts, producer.WithNamespace(cfg.Namespace))
	}
	if cfg.AclEnabled && cfg.AccessKey != "" {
		opts = append(opts, producer.WithCredentials(primitive.Credentials{
			AccessKey: cfg.AccessKey,
			SecretKey: password,
		}))
	}
	p, err := rocketmq.NewProducer(opts...)
	if err != nil {
		return nil, fmt.Errorf("创建 RocketMQ producer 失败: %w", err)
	}
	if err := p.Start(); err != nil {
		return nil, fmt.Errorf("启动 RocketMQ producer 失败: %w", err)
	}
	return p, nil
}

func buildRocketMQPullConsumer(_ context.Context, cfg *asset_entity.RocketMQConfig, password string, resolver *tunnelNsResolver) (rocketmq.PullConsumer, error) {
	addrs, err := primitive.NewNamesrvAddr(cfg.NameServers...)
	if err != nil {
		return nil, fmt.Errorf("解析 RocketMQ nameserver 失败: %w", err)
	}
	groupName := strings.TrimSpace(cfg.GroupName)
	if groupName == "" {
		groupName = "opskat-browse-" + resolveRocketMQClientID(cfg)
	}
	opts := []consumer.Option{
		consumer.WithNameServer(addrs),
		consumer.WithGroupName(groupName),
		consumer.WithInstance("opskat-rocketmq-browse-" + resolveRocketMQClientID(cfg)),
	}
	if resolver != nil {
		opts = append(opts, consumer.WithNsResolver(resolver))
	}
	if strings.TrimSpace(cfg.Namespace) != "" {
		opts = append(opts, consumer.WithNamespace(cfg.Namespace))
	}
	if cfg.AclEnabled && cfg.AccessKey != "" {
		opts = append(opts, consumer.WithCredentials(primitive.Credentials{
			AccessKey: cfg.AccessKey,
			SecretKey: password,
		}))
	}
	pc, err := rocketmq.NewPullConsumer(opts...)
	if err != nil {
		return nil, fmt.Errorf("创建 RocketMQ pull consumer 失败: %w", err)
	}
	if err := pc.Start(); err != nil {
		return nil, fmt.Errorf("启动 RocketMQ pull consumer 失败: %w", err)
	}
	return pc, nil
}

// RocketMQConfigFingerprint 用于检测配置变更以驱逐缓存。
// TLS / proxy 字段仍纳入 fingerprint 便于历史资产;SDK 当前未消费,但切换 SDK
// 版本时不会因为旧缓存命中而漏配。
func RocketMQConfigFingerprint(asset *asset_entity.Asset, cfg *asset_entity.RocketMQConfig) string {
	addrs := normalizeRocketMQNameServers(cfg.NameServers)
	tunnelID := int64(0)
	if asset != nil {
		tunnelID = asset.SSHTunnelID
	}
	if tunnelID == 0 {
		tunnelID = cfg.SSHAssetID
	}
	passwordRef := ""
	if cfg.CredentialID > 0 {
		passwordRef = fmt.Sprintf("cred:%d", cfg.CredentialID)
	} else if cfg.SecretKey != "" {
		passwordRef = "inline:" + hashString(cfg.SecretKey)
	}
	proxyRef := ""
	if cfg.ProxyChain != nil && len(cfg.ProxyChain.Layers) > 0 {
		if normalized := asset_entity.NormalizeProxyChain(cfg.ProxyChain); normalized != nil {
			var layerRefs []string
			for _, layer := range normalized.Layers {
				layerRefs = append(layerRefs, strings.Join([]string{
					layer.Type, layer.Host, strconv.Itoa(layer.Port), strconv.FormatInt(layer.SSHAssetID, 10),
					layer.Username, hashString(layer.Password), hashString(layer.URL), hashString(layer.Token),
					strconv.Itoa(layer.TimeoutSeconds),
				}, "|"))
			}
			proxyRef = strings.Join(layerRefs, "||")
		}
	} else if cfg.Proxy != nil {
		proxyRef = strings.Join([]string{
			cfg.Proxy.Type, cfg.Proxy.Host, strconv.Itoa(cfg.Proxy.Port),
			cfg.Proxy.Username, hashString(cfg.Proxy.Password),
		}, "|")
	}
	parts := []string{
		strings.Join(addrs, ","),
		cfg.Namespace,
		cfg.GroupName,
		cfg.ClientID,
		strconv.FormatBool(cfg.AclEnabled),
		cfg.AccessKey,
		passwordRef,
		strconv.FormatBool(cfg.TLS),
		strconv.FormatBool(cfg.TLSInsecure),
		cfg.TLSServerName,
		cfg.TLSCAFile,
		cfg.TLSCertFile,
		cfg.TLSKeyFile,
		strconv.FormatInt(tunnelID, 10),
		proxyRef,
	}
	return hashString(strings.Join(parts, "\x00"))
}

func normalizeRocketMQNameServers(addrs []string) []string {
	out := make([]string, 0, len(addrs))
	seen := make(map[string]bool, len(addrs))
	for _, a := range addrs {
		a = strings.TrimSpace(a)
		if a == "" || seen[a] {
			continue
		}
		seen[a] = true
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

func resolveRocketMQClientID(cfg *asset_entity.RocketMQConfig) string {
	if strings.TrimSpace(cfg.ClientID) != "" {
		return strings.TrimSpace(cfg.ClientID)
	}
	return "opskat-rocketmq"
}

// ResolveRocketMQPool 暴露默认池供 service 与测试连接共享。
func ResolveRocketMQPool() *RocketMQClientManager { return globalRocketMQPool }

// tunnelListener 为单个真实 nameserver 启动的本地端口转发:
// 监听 127.0.0.1:<random>,每条 accepted conn 通过 sshpool 拨号到真实 host:port,
// 然后双向 io.Copy 桥接。任何一端关闭时双方都关闭。
type tunnelListener struct {
	localAddr string
	listener  net.Listener
	cancel    context.CancelFunc
	done      chan struct{}
}

func (l *tunnelListener) Close() error {
	l.cancel()
	var err error
	if l.listener != nil {
		err = l.listener.Close()
	}
	if l.done != nil {
		<-l.done
	}
	return err
}

// tunnelNsResolver 把 RocketMQ SDK 的 NsResolver 接口映射到一组本地 listener。
// 同一 entry 内的 admin / producer / pull consumer 共用这组 listener,避免每个
// 客户端都开一组端口。每条 accepted conn 通过 sshpool 拨号到真实 nameserver。
type tunnelNsResolver struct {
	tunnelID  int64
	addrs     []string
	sshPool   *sshpool.Pool
	mu        sync.Mutex
	listeners []*tunnelListener
	closed    bool
}

var _ primitive.NsResolver = (*tunnelNsResolver)(nil)

func newTunnelNsResolver(tunnelID int64, addrs []string, pool *sshpool.Pool) (*tunnelNsResolver, error) {
	if tunnelID == 0 {
		return nil, errors.New("rocketmq 隧道: tunnelID 不能为 0")
	}
	if pool == nil {
		return nil, errors.New("rocketmq 隧道: sshPool 不能为 nil")
	}
	if len(addrs) == 0 {
		return nil, errors.New("rocketmq 隧道: nameserver 列表为空")
	}
	r := &tunnelNsResolver{
		tunnelID: tunnelID,
		addrs:    append([]string(nil), addrs...),
		sshPool:  pool,
	}
	// listener 必须在构造期启动:primitive.NsResolver.Resolve() 只能返回 []string,
	// 没有回传 error 的通道。若推迟到 Resolve() 再启动,失败时就只剩两种选择——
	// 返回原始 nameserver(绕过用户配置的隧道明文直连)或返回空(SDK 里静默重试)。
	// 在这里失败,错误能一路传到 DialRocketMQAdmin / AcquireXxx,连接创建直接失败。
	if err := r.start(); err != nil {
		_ = r.Close()
		return nil, err
	}
	return r, nil
}

// Resolve 返回本地 listener 地址。构造期已保证 listener 全部就绪,所以这里
// 不做懒启动,也绝不回落到真实 nameserver——隧道资产必须走隧道或者失败。
func (r *tunnelNsResolver) Resolve() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	addrs := make([]string, 0, len(r.listeners))
	for _, l := range r.listeners {
		addrs = append(addrs, l.localAddr)
	}
	return addrs
}

func (r *tunnelNsResolver) Description() string {
	return fmt.Sprintf("rocketmq ssh tunnel resolver (asset=%d, ns=%d)", r.tunnelID, len(r.addrs))
}

func (r *tunnelNsResolver) start() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, addr := range r.addrs {
		host, port, err := splitKafkaAddr(addr)
		if err != nil {
			return fmt.Errorf("rocketmq 隧道 nameserver 无效 %q: %w", addr, err)
		}
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return fmt.Errorf("rocketmq 隧道本地 listener 失败: %w", err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		entry := &tunnelListener{
			localAddr: l.Addr().String(),
			listener:  l,
			cancel:    cancel,
			done:      make(chan struct{}),
		}
		r.listeners = append(r.listeners, entry)
		go r.acceptLoop(entry, host, port, ctx)
	}
	return nil
}

func (r *tunnelNsResolver) acceptLoop(entry *tunnelListener, host string, port int, ctx context.Context) {
	defer close(entry.done)
	for {
		conn, err := entry.listener.Accept()
		if err != nil {
			if !errors.Is(err, net.ErrClosed) {
				logger.Default().Warn("rocketmq 隧道 accept 退出", zap.Error(err))
			}
			return
		}
		go r.bridge(ctx, conn, host, port)
	}
}

func (r *tunnelNsResolver) bridge(ctx context.Context, local net.Conn, host string, port int) {
	defer local.Close()
	// 桥接跑在独立 goroutine 里:即便上游传一个不可解析的状态(dialer=nil、
	// SSH 资产被删除等),也不应让 host 进程被 panic 拖垮。
	defer func() {
		if rec := recover(); rec != nil {
			logger.Default().Warn("rocketmq 隧道桥接 panic",
				zap.Int64("asset_id", r.tunnelID),
				zap.Any("panic", rec))
		}
	}()
	remote, err := NewSSHTunnel(r.tunnelID, host, port, r.sshPool).Dial(ctx)
	if err != nil {
		logger.Default().Warn("rocketmq 隧道拨号失败", zap.Error(err))
		return
	}
	defer remote.Close()
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(remote, local)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(local, remote)
		done <- struct{}{}
	}()
	<-done
}

func (r *tunnelNsResolver) Close() error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	listeners := r.listeners
	r.listeners = nil
	r.mu.Unlock()
	var firstErr error
	for _, l := range listeners {
		if err := l.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
