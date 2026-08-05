package connpool

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/opskat/opskat/internal/model/entity/asset_entity"
	"github.com/opskat/opskat/internal/sshpool"
)

// TestRocketMQConfigFingerprint_TunnelAndSecretChange 锁定 fingerprint 必变更:
//  1. SSHTunnelID 改变 → 指纹不同
//  2. SecretKey 改变 → 指纹不同
//  3. ACL 凭据来源(credential_id vs inline) → 指纹不同
//  4. 名称/顺序/空白归一化后保持稳定
//  5. 完全相同的 cfg 必须产出相同 fingerprint(用于缓存命中)
func TestRocketMQConfigFingerprint_TunnelAndSecretChange(t *testing.T) {
	base := &asset_entity.Asset{ID: 1, Type: asset_entity.AssetTypeRocketMQ}
	baseCfg := func() *asset_entity.RocketMQConfig {
		return &asset_entity.RocketMQConfig{
			NameServers: []string{"10.0.0.1:9876", "10.0.0.2:9876"},
			AclEnabled:  true,
			AccessKey:   "AK_TEST",
			SecretKey:   "secret-A",
		}
	}

	fp1 := RocketMQConfigFingerprint(base, baseCfg())
	fp2 := RocketMQConfigFingerprint(base, baseCfg())
	require.Equal(t, fp1, fp2, "同一 cfg 必产出稳定 fingerprint")

	// tunnel 变更
	tunnelCfg := baseCfg()
	tunnelCfg.SSHAssetID = 99
	fpTunnel := RocketMQConfigFingerprint(base, tunnelCfg)
	require.NotEqual(t, fp1, fpTunnel, "SSHAssetID 变更必须影响 fingerprint")

	assetTunnel := &asset_entity.Asset{ID: 1, Type: asset_entity.AssetTypeRocketMQ, SSHTunnelID: 99}
	fpAssetTunnel := RocketMQConfigFingerprint(assetTunnel, baseCfg())
	require.Equal(t, fpTunnel, fpAssetTunnel, "Asset.SSHTunnelID 与 cfg.SSHAssetID 应被同等看待")

	// 凭据变更
	secretCfg := baseCfg()
	secretCfg.SecretKey = "secret-B"
	fpSecret := RocketMQConfigFingerprint(base, secretCfg)
	require.NotEqual(t, fp1, fpSecret, "SecretKey 变更必须影响 fingerprint")

	credCfg := baseCfg()
	credCfg.CredentialID = 7
	credCfg.SecretKey = ""
	fpCred := RocketMQConfigFingerprint(base, credCfg)
	require.NotEqual(t, fp1, fpCred, "凭据来源变化(credential_id vs inline)必须影响 fingerprint")

	// 顺序归一化
	reorderCfg := baseCfg()
	reorderCfg.NameServers = []string{"10.0.0.2:9876", "  10.0.0.1:9876  "}
	fpReorder := RocketMQConfigFingerprint(base, reorderCfg)
	require.Equal(t, fp1, fpReorder, "nameserver 顺序/空白归一化后 fingerprint 必须稳定")

	// 空白/空字符串过滤
	dupCfg := baseCfg()
	dupCfg.NameServers = []string{"10.0.0.1:9876", "", "  ", "10.0.0.2:9876"}
	fpDup := RocketMQConfigFingerprint(base, dupCfg)
	require.Equal(t, fp1, fpDup, "空/重复 nameserver 必须被忽略")

	// ACL 切换
	noAclCfg := baseCfg()
	noAclCfg.AclEnabled = false
	fpNoAcl := RocketMQConfigFingerprint(base, noAclCfg)
	require.NotEqual(t, fp1, fpNoAcl, "acl_enabled 翻转必须影响 fingerprint")
}

// TestRocketMQConfigFingerprint_ProxyChainChange 锁定 proxy chain 在 fingerprint 中被识别,
// 任何 layer 字段变更必须影响 fingerprint(便于密钥/拓扑变更时主动驱逐缓存)。
func TestRocketMQConfigFingerprint_ProxyChainChange(t *testing.T) {
	a := &asset_entity.Asset{ID: 1, Type: asset_entity.AssetTypeRocketMQ}
	base := &asset_entity.RocketMQConfig{
		NameServers: []string{"10.0.0.1:9876"},
		ProxyChain: &asset_entity.ProxyChainConfig{
			Layers: []asset_entity.ProxyChainLayer{
				{Type: "socks5", Host: "proxy", Port: 1080, Username: "u", Password: "p"},
			},
		},
	}
	fp1 := RocketMQConfigFingerprint(a, base)

	pw := base
	pw.ProxyChain.Layers[0].Password = "different"
	fp2 := RocketMQConfigFingerprint(a, pw)
	require.NotEqual(t, fp1, fp2, "proxy layer 密码变更必须影响 fingerprint")

	host := base
	host.ProxyChain.Layers[0].Host = "other"
	fp3 := RocketMQConfigFingerprint(a, host)
	require.NotEqual(t, fp1, fp3, "proxy layer 主机变更必须影响 fingerprint")
}

// TestResolveRocketMQNsResolver_NoTunnel 无隧道场景必须返回 nil(让 SDK 走静态 NameServer)。
func TestResolveRocketMQNsResolver_NoTunnel(t *testing.T) {
	t.Run("no tunnel id", func(t *testing.T) {
		r, err := resolveRocketMQNsResolver(nil, &asset_entity.RocketMQConfig{NameServers: []string{"10.0.0.1:9876"}}, nil)
		require.NoError(t, err)
		require.Nil(t, r, "无 tunnel 必须返回 nil")
	})
	t.Run("tunnel id but no ssh pool", func(t *testing.T) {
		a := &asset_entity.Asset{ID: 1, SSHTunnelID: 99}
		_, err := resolveRocketMQNsResolver(a, &asset_entity.RocketMQConfig{NameServers: []string{"10.0.0.1:9876"}}, nil)
		require.Error(t, err,
			"配置了隧道但无 sshpool 时必须失败——返回 nil resolver 会让 SDK 明文直连真实 nameserver")
	})
	t.Run("cfg.SSHAssetID legacy fallback", func(t *testing.T) {
		cfg := &asset_entity.RocketMQConfig{NameServers: []string{"10.0.0.1:9876"}, SSHAssetID: 7}
		pool := sshpool.NewPool(nil, time.Minute)
		defer pool.Close()
		r, err := resolveRocketMQNsResolver(nil, cfg, pool)
		require.NoError(t, err)
		require.NotNil(t, r, "cfg.SSHAssetID 应作为历史兼容入口")
		defer func() { _ = r.Close() }()
		require.Equal(t, int64(7), r.tunnelID)
	})
}

// TestResolveRocketMQNsResolver_TunnelStartsListener 隧道模式下 listener 在构造期就已启动,
// 且每个 nameserver 都对应一个 127.0.0.1:port。
func TestResolveRocketMQNsResolver_TunnelStartsListener(t *testing.T) {
	cfg := &asset_entity.RocketMQConfig{
		NameServers: []string{"10.0.0.1:9876", "10.0.0.2:9876"},
		SSHAssetID:  1,
	}
	pool := sshpool.NewPool(nil, time.Minute)
	defer pool.Close()

	r, err := resolveRocketMQNsResolver(nil, cfg, pool)
	require.NoError(t, err)
	require.NotNil(t, r)
	defer func() { _ = r.Close() }()

	addrs := r.Resolve()
	require.Len(t, addrs, 2, "每个 nameserver 都应映射到一个本地 listener")

	for _, addr := range addrs {
		host, port, err := net.SplitHostPort(addr)
		require.NoError(t, err, "listener 地址必须是 host:port 形态")
		assert.Equal(t, "127.0.0.1", host, "listener 必须绑在 loopback")
		assert.NotEmpty(t, port)
		assert.NotContains(t, cfg.NameServers, addr, "Resolve 绝不能返回真实 nameserver")
	}

	// 再次调用必须返回相同端口(只启动一次)。
	again := r.Resolve()
	require.Equal(t, addrs, again, "Resolve 第二次必须复用 listener,不重开")
}

// TestResolveRocketMQNsResolver_InvalidNameserver 隧道 listener 无法为某个 nameserver
// 建立时,必须让连接创建失败——绝不能 fallback 到原始地址绕开隧道。
func TestResolveRocketMQNsResolver_InvalidNameserver(t *testing.T) {
	pool := sshpool.NewPool(nil, time.Minute)
	defer pool.Close()

	r, err := resolveRocketMQNsResolver(nil, &asset_entity.RocketMQConfig{
		NameServers: []string{"not-a-valid-addr"},
		SSHAssetID:  1,
	}, pool)
	require.Error(t, err, "隧道启动失败必须 fail-closed,错误要传回调用方")
	assert.Nil(t, r, "失败时不得返回一个会吐出真实 nameserver 的 resolver")
}

// TestDialRocketMQAdmin_TunnelFailurePropagates 隧道启动失败时 DialRocketMQAdmin
// 必须直接返回错误,不能带着"无隧道"的连接继续拨号。
func TestDialRocketMQAdmin_TunnelFailurePropagates(t *testing.T) {
	pool := sshpool.NewPool(nil, time.Minute)
	defer pool.Close()

	a := &asset_entity.Asset{ID: 1, Type: asset_entity.AssetTypeRocketMQ, SSHTunnelID: 5}
	cfg := &asset_entity.RocketMQConfig{NameServers: []string{"not-a-valid-addr"}}

	client, err := DialRocketMQAdmin(context.Background(), a, cfg, "", pool)
	require.Error(t, err, "隧道启动失败必须阻断连接创建")
	assert.Nil(t, client)
}

// TestTunnelNsResolver_CloseIsIdempotent Close 必须可重入,且不阻塞调用方。
func TestTunnelNsResolver_CloseIsIdempotent(t *testing.T) {
	cfg := &asset_entity.RocketMQConfig{
		NameServers: []string{"10.0.0.1:9876"},
		SSHAssetID:  1,
	}
	pool := sshpool.NewPool(nil, time.Minute)
	defer pool.Close()

	r, err := resolveRocketMQNsResolver(nil, cfg, pool)
	require.NoError(t, err)
	require.NotNil(t, r)
	_ = r.Resolve()

	done := make(chan error, 1)
	go func() { done <- r.Close() }()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("Close 阻塞超过 2s")
	}
	// 第二次 Close 也必须立刻返回。
	require.NoError(t, r.Close(), "Close 必须可重入")
	assert.Nil(t, r.Resolve(), "已关闭 resolver 必须返回 nil,而不是真实 nameserver")
}

// TestTunnelNsResolver_Description 锁定 SDK 内部的日志/路由识别字段稳定。
func TestTunnelNsResolver_Description(t *testing.T) {
	pool := sshpool.NewPool(nil, time.Minute)
	defer pool.Close()
	r, err := newTunnelNsResolver(7, []string{"10.0.0.1:9876"}, pool)
	require.NoError(t, err)
	defer func() { _ = r.Close() }()
	desc := r.Description()
	assert.True(t, strings.Contains(desc, "rocketmq"), "Description 应注明用途")
	assert.True(t, strings.Contains(desc, "7"), "Description 应含 tunnel id 用于排障")
}

// TestNewTunnelNsResolver_RejectsZero 守卫: tunnelID=0 / pool=nil / 空 addrs 必须 fail。
func TestNewTunnelNsResolver_RejectsZero(t *testing.T) {
	pool := sshpool.NewPool(nil, time.Minute)
	defer pool.Close()

	_, err := newTunnelNsResolver(0, []string{"x:1"}, pool)
	assert.Error(t, err, "tunnelID=0 必须拒绝")

	_, err = newTunnelNsResolver(1, []string{"x:1"}, nil)
	assert.Error(t, err, "nil pool 必须拒绝")

	_, err = newTunnelNsResolver(1, nil, pool)
	assert.Error(t, err, "空 addrs 必须拒绝")
}

// TestBuildRocketMQAdminOpts_NamespaceAndACL 锁定 namespace / ACL 的 option 注入,
// 防止回退到"静默丢弃凭据"。
func TestBuildRocketMQAdminOpts_NamespaceAndACL(t *testing.T) {
	cfg := &asset_entity.RocketMQConfig{
		NameServers: []string{"10.0.0.1:9876"},
		Namespace:   "ns-test",
		AclEnabled:  true,
		AccessKey:   "AK",
	}

	opts, err := buildRocketMQAdminOpts(cfg, "SK", nil)
	require.NoError(t, err)
	require.Len(t, opts, 2, "namespace + credentials")

	// 关闭 ACL,只剩 namespace。
	noAcl := *cfg
	noAcl.AclEnabled = false
	opts, err = buildRocketMQAdminOpts(&noAcl, "", nil)
	require.NoError(t, err)
	require.Len(t, opts, 1)

	// 全部关闭。
	empty := &asset_entity.RocketMQConfig{NameServers: []string{"10.0.0.1:9876"}}
	opts, err = buildRocketMQAdminOpts(empty, "", nil)
	require.NoError(t, err)
	require.Empty(t, opts)
}

// TestBuildRocketMQAdminOpts_BadNameserver 非法 nameserver 必须 fail-fast。
func TestBuildRocketMQAdminOpts_BadNameserver(t *testing.T) {
	_, err := buildRocketMQAdminOpts(&asset_entity.RocketMQConfig{NameServers: []string{""}}, "", nil)
	require.Error(t, err)
}

// TestResolveRocketMQClientID_Default 用户未填 ClientID 时落到默认名,而不是空串。
func TestResolveRocketMQClientID_Default(t *testing.T) {
	assert.Equal(t, "opskat-rocketmq", resolveRocketMQClientID(&asset_entity.RocketMQConfig{}))
	assert.Equal(t, "user-supplied", resolveRocketMQClientID(&asset_entity.RocketMQConfig{ClientID: "  user-supplied  "}))
}

// TestDialRocketMQAdmin_NoNameserver 兜底校验: 空 nameserver 在 dial 入口必须报错。
func TestDialRocketMQAdmin_NoNameserver(t *testing.T) {
	_, err := DialRocketMQAdmin(context.Background(), nil,
		&asset_entity.RocketMQConfig{}, "", nil)
	require.Error(t, err, "空 nameserver 必须 fail-fast,不应走到 SDK")
}

// TestTunnelNsResolver_BridgeDoesNotCrash 守卫: 即使 SSH pool 拨号失败,
// bridge goroutine 必须用 recover 接住,不能让 panic 拖垮 host 进程。
func TestTunnelNsResolver_BridgeDoesNotCrash(t *testing.T) {
	cfg := &asset_entity.RocketMQConfig{
		NameServers: []string{"10.0.0.1:9876"},
		SSHAssetID:  1,
	}
	// pool 用 nil dialer 触发 panic 路径。
	pool := sshpool.NewPool(nil, time.Minute)
	defer pool.Close()

	r, err := resolveRocketMQNsResolver(nil, cfg, pool)
	require.NoError(t, err)
	require.NotNil(t, r)
	defer func() { _ = r.Close() }()

	addrs := r.Resolve()
	require.NotEmpty(t, addrs)

	// 真实连一次,触发 accept → bridge → 拨号失败 → recover 路径。
	conn, err := net.DialTimeout("tcp", addrs[0], time.Second)
	require.NoError(t, err, "本地 listener 必须能连接")
	_ = conn.Close()

	// 给 goroutine 一点时间处理 accept 与 panic recover。
	time.Sleep(150 * time.Millisecond)

	// 测试运行到这里没崩 = recover 生效。
	assert.True(t, true)
}
