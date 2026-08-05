package connpool

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"hash/fnv"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cago-frame/cago/pkg/logger"
	elastic "github.com/elastic/go-elasticsearch/v7"
	"github.com/elastic/go-elasticsearch/v7/esapi"
	"go.uber.org/zap"

	"github.com/opskat/opskat/internal/assetconn"
	"github.com/opskat/opskat/internal/model/entity/asset_entity"
	"github.com/opskat/opskat/internal/sshpool"
)

const (
	defaultESClientTTL      = 10 * time.Minute
	defaultESMaxCached      = 16
	defaultESRequestTimeout = 30 * time.Second
)

type esClientEntry struct {
	assetID     int64
	fingerprint string
	client      *elastic.Client
	// closeIdle 关闭该 client 底层 http.Transport 的空闲连接。entry 被驱逐/关闭时
	// 必须调用:go-elasticsearch 的 client 没有 Close(),不主动关闭的话 keep-alive
	// 连接会一直挂在 transport 上直到 IdleConnTimeout,资产改配后仍占着旧连接。
	closeIdle func()
	lastUsed  time.Time
	refs      int
	closing   bool
}

type ElasticsearchClientManager struct {
	sshPool *sshpool.Pool
	ttl     time.Duration
	max     int
	mu      sync.Mutex
	clients map[string]*esClientEntry
}

func NewElasticsearchClientManager(sshPool *sshpool.Pool) *ElasticsearchClientManager {
	return &ElasticsearchClientManager{
		sshPool: sshPool,
		ttl:     defaultESClientTTL,
		max:     defaultESMaxCached,
		clients: make(map[string]*esClientEntry),
	}
}

func (m *ElasticsearchClientManager) Acquire(ctx context.Context, asset *asset_entity.Asset, cfg *asset_entity.ElasticsearchConfig, password string) (*elastic.Client, func(), error) {
	if asset == nil || cfg == nil {
		return nil, nil, fmt.Errorf("elasticsearch 资产配置为空")
	}
	fingerprint := ElasticsearchConfigFingerprint(asset, cfg, password)
	key := fmt.Sprintf("%d:%s", asset.ID, fingerprint)
	now := time.Now()

	m.mu.Lock()
	m.closeStaleLocked(asset.ID, fingerprint, now)
	if entry := m.clients[key]; entry != nil {
		entry.lastUsed = now
		entry.refs++
		m.mu.Unlock()
		return entry.client, m.releaser(entry), nil
	}
	m.mu.Unlock()

	client, closeIdle, err := DialElasticsearch(ctx, asset, cfg, password, m.sshPool)
	if err != nil {
		return nil, nil, err
	}

	m.mu.Lock()
	if entry := m.clients[key]; entry != nil {
		entry.lastUsed = now
		entry.refs++
		m.mu.Unlock()
		closeIdle()
		return entry.client, m.releaser(entry), nil
	}
	entry := &esClientEntry{
		assetID:     asset.ID,
		fingerprint: fingerprint,
		client:      client,
		closeIdle:   closeIdle,
		lastUsed:    now,
		refs:        1,
	}
	m.clients[key] = entry
	m.evictOverflowLocked()
	m.mu.Unlock()
	return client, m.releaser(entry), nil
}

func (m *ElasticsearchClientManager) releaser(entry *esClientEntry) func() {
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

// closeEntry 释放 entry 持有的传输层资源。幂等:重复调用只是再次关闭空闲连接。
func (m *ElasticsearchClientManager) closeEntry(entry *esClientEntry) {
	if entry != nil && entry.closeIdle != nil {
		entry.closeIdle()
	}
}

func (m *ElasticsearchClientManager) CloseAsset(assetID int64) {
	m.mu.Lock()
	var toClose []*esClientEntry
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

func (m *ElasticsearchClientManager) Close() {
	m.mu.Lock()
	var toClose []*esClientEntry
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

func (m *ElasticsearchClientManager) closeStaleLocked(assetID int64, fingerprint string, now time.Time) {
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

func (m *ElasticsearchClientManager) evictOverflowLocked() {
	for len(m.clients) > m.max {
		var oldestKey string
		var oldestEntry *esClientEntry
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
	assetconn.RegisterInvalidator("elasticsearch", func(_ context.Context, assetID int64) error {
		InvalidateElasticsearch(assetID)
		return nil
	})
}

var globalElasticPool = NewElasticsearchClientManager(nil)

// InvalidateElasticsearch 在资产变更/删除时丢掉缓存的客户端。
func InvalidateElasticsearch(assetID int64) {
	globalElasticPool.CloseAsset(assetID)
}

// DialElasticsearch 建立一次性连接并探测可用性。返回的 closeIdle 释放底层
// http.Transport 的空闲连接——go-elasticsearch 的 Client 没有 Close(),调用方
// 不主动释放就只能等 IdleConnTimeout。池化路径由 ElasticsearchClientManager 代管。
func DialElasticsearch(ctx context.Context, asset *asset_entity.Asset, cfg *asset_entity.ElasticsearchConfig, password string, sshPool *sshpool.Pool) (*elastic.Client, func(), error) {
	clientCfg, err := BuildElasticsearchConfig(asset, cfg, password, sshPool)
	if err != nil {
		return nil, nil, err
	}
	closeIdle := func() {}
	if tp, ok := clientCfg.Transport.(*http.Transport); ok {
		closeIdle = tp.CloseIdleConnections
	}
	client, err := elastic.NewClient(*clientCfg)
	if err != nil {
		closeIdle()
		return nil, nil, fmt.Errorf("创建 Elasticsearch 客户端失败: %w", err)
	}
	probeCtx, cancel := context.WithTimeout(ctx, elasticsearchProbeTimeout(cfg))
	defer cancel()
	req := esapi.InfoRequest{}
	resp, err := req.Do(probeCtx, client)
	if err != nil {
		closeIdle()
		return nil, nil, fmt.Errorf("elasticsearch 探测失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.IsError() {
		closeIdle()
		return nil, nil, fmt.Errorf("elasticsearch 探测失败: status=%s", resp.Status())
	}
	return client, closeIdle, nil
}

func elasticsearchProbeTimeout(cfg *asset_entity.ElasticsearchConfig) time.Duration {
	if cfg != nil && cfg.RequestTimeoutSeconds > 0 {
		return time.Duration(cfg.RequestTimeoutSeconds) * time.Second
	}
	return 10 * time.Second
}

// BuildElasticsearchConfig 把 ElasticsearchConfig + 解密后的明文密码组装为 *elastic.Config;
// SSH 隧道 / SOCKS5 代理 / TLS CA 通过自定义 http.Transport 注入;
// 使用 resolver with context dialer。
func BuildElasticsearchConfig(asset *asset_entity.Asset, cfg *asset_entity.ElasticsearchConfig, password string, sshPool *sshpool.Pool) (*elastic.Config, error) {
	addresses := normalizeElasticsearchURLs(cfg.URLs)
	if len(addresses) == 0 {
		return nil, fmt.Errorf("elasticsearch url不能为空")
	}
	timeout := defaultESRequestTimeout
	if cfg.RequestTimeoutSeconds > 0 {
		timeout = time.Duration(cfg.RequestTimeoutSeconds) * time.Second
	}
	clientCfg := elastic.Config{
		Addresses: addresses,
		Transport: buildESTransport(asset, cfg, sshPool, timeout),
	}
	auth := strings.ToLower(strings.TrimSpace(cfg.AuthType))
	if auth == "" {
		auth = asset_entity.ElasticAuthNone
	}
	switch auth {
	case asset_entity.ElasticAuthBasic:
		clientCfg.Username = cfg.Username
		clientCfg.Password = password
	case asset_entity.ElasticAuthAPIKey:
		clientCfg.APIKey = password
	}
	return &clientCfg, nil
}

func buildESTransport(asset *asset_entity.Asset, cfg *asset_entity.ElasticsearchConfig, sshPool *sshpool.Pool, timeout time.Duration) http.RoundTripper {
	tlsConfig := buildESOptionalTLSConfig(cfg)
	dialer := buildESDialFunc(asset, cfg, sshPool)
	tp := &http.Transport{
		TLSClientConfig:       tlsConfig,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: timeout,
		ExpectContinueTimeout: 1 * time.Second,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConnsPerHost:   4,
		Proxy: func(req *http.Request) (*url.URL, error) {
			// 让 transport 总是用我们自己的 dialer,不走环境代理
			return nil, nil
		},
		DialContext: dialer,
	}
	return tp
}

func buildESOptionalTLSConfig(cfg *asset_entity.ElasticsearchConfig) *tls.Config {
	if cfg == nil {
		return nil
	}
	if !cfg.TLS && !anyHTTPSElasticsearchURL(cfg.URLs) {
		return nil
	}
	var rootCAs *x509.CertPool
	if strings.TrimSpace(cfg.TLSCAFile) != "" {
		ca, err := os.ReadFile(cfg.TLSCAFile)
		if err != nil {
			logger.Default().Warn("read elasticsearch TLS CA", zap.Error(err))
		} else {
			rootCAs = x509.NewCertPool()
			if !rootCAs.AppendCertsFromPEM(ca) {
				logger.Default().Warn("parse elasticsearch TLS CA failed")
				rootCAs = nil
			}
		}
	}
	tlsCfg := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: cfg.TLSInsecure,
		RootCAs:            rootCAs,
	}
	if strings.TrimSpace(cfg.TLSServerName) != "" {
		tlsCfg.ServerName = cfg.TLSServerName
	}
	if cfg.TLSCertFile != "" && cfg.TLSKeyFile != "" {
		if cert, err := tls.LoadX509KeyPair(cfg.TLSCertFile, cfg.TLSKeyFile); err == nil {
			tlsCfg.Certificates = []tls.Certificate{cert}
		} else {
			logger.Default().Warn("load elasticsearch TLS client cert", zap.Error(err))
		}
	} else if (cfg.TLSCertFile == "") != (cfg.TLSKeyFile == "") {
		logger.Default().Warn("elasticsearch TLS客户端证书和私钥必须同时配置")
	}
	return tlsCfg
}

func buildESDialFunc(asset *asset_entity.Asset, cfg *asset_entity.ElasticsearchConfig, sshPool *sshpool.Pool) func(context.Context, string, string) (net.Conn, error) {
	tunnelID := int64(0)
	if asset != nil {
		tunnelID = asset.SSHTunnelID
	}
	if tunnelID == 0 {
		tunnelID = cfg.SSHAssetID
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		switch {
		case cfg.ProxyChain != nil:
			dial, err := chainDialFunc(ctx, cfg.ProxyChain)
			if err != nil {
				return nil, err
			}
			return dial(ctx, addr)
		case tunnelID > 0 && sshPool != nil:
			host, port, err := splitKafkaAddr(addr)
			if err != nil {
				return nil, err
			}
			return NewSSHTunnel(tunnelID, host, port, sshPool).Dial(ctx)
		case cfg.Proxy != nil:
			dial := proxyDialFunc(cfg.Proxy)
			return dial(ctx, addr)
		default:
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		}
	}
}

func anyHTTPSElasticsearchURL(urls []string) bool {
	for _, u := range urls {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(u)), "https://") {
			return true
		}
	}
	return false
}

func normalizeElasticsearchURLs(urls []string) []string {
	out := make([]string, 0, len(urls))
	seen := make(map[string]bool, len(urls))
	for _, u := range urls {
		u = strings.TrimSpace(u)
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		out = append(out, u)
	}
	sort.Strings(out)
	return out
}

// ElasticsearchConfigFingerprint 用于检测配置变更以驱逐缓存。
// 必须把 password 也纳入（APIKey/Basic 都是 secret 维度),避免密钥旋转后还在用旧 client。
func ElasticsearchConfigFingerprint(asset *asset_entity.Asset, cfg *asset_entity.ElasticsearchConfig, password string) string {
	urls := normalizeElasticsearchURLs(cfg.URLs)
	tunnelID := int64(0)
	if asset != nil {
		tunnelID = asset.SSHTunnelID
	}
	if tunnelID == 0 {
		tunnelID = cfg.SSHAssetID
	}
	passwordRef := ""
	switch strings.ToLower(strings.TrimSpace(cfg.AuthType)) {
	case "", asset_entity.ElasticAuthNone:
		passwordRef = ""
	case asset_entity.ElasticAuthAPIKey:
		if cfg.APIKeyCredentialID > 0 {
			passwordRef = fmt.Sprintf("apicred:%d", cfg.APIKeyCredentialID)
		} else if cfg.APIKey != "" {
			passwordRef = "apiinline:" + hashString(password)
		}
	default:
		if cfg.CredentialID > 0 {
			passwordRef = fmt.Sprintf("cred:%d", cfg.CredentialID)
		} else if password != "" {
			passwordRef = "inline:" + hashString(password)
		}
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
		strings.Join(urls, ","),
		strings.ToLower(strings.TrimSpace(cfg.AuthType)),
		cfg.Username,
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

// ResolveElasticsearchPool 暴露默认池供 service 与测试连接共享。
func ResolveElasticsearchPool() *ElasticsearchClientManager { return globalElasticPool }

// FNV 64a 哈希字符串为 16 进制短串,用于指纹字段拼接避免敏感信息明文进入 fingerprint。
func fnvHashString(value string) string {
	h := fnv.New64a()
	if _, err := h.Write([]byte(value)); err != nil {
		logger.Default().Warn("hash config", zap.Error(err))
	}
	return strconv.FormatUint(h.Sum64(), 16)
}

var _ = fnvHashString // 保持 fnv 导入直至后续 inline 替换为 hashString。
