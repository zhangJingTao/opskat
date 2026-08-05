package connpool

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	elastic "github.com/elastic/go-elasticsearch/v7"
	"github.com/elastic/go-elasticsearch/v7/esapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/opskat/opskat/internal/model/entity/asset_entity"
)

// esInfoServer 返回一个能应答 GET / (esapi.InfoRequest) 的假 ES,并统计服务端
// 观察到的连接开/关。DialElasticsearch 的探测走的就是这个端点。
func esInfoServer(t *testing.T) (*httptest.Server, func() int) {
	t.Helper()
	var mu sync.Mutex
	closedConns := 0
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Elastic-Product", "Elasticsearch")
		_, _ = w.Write([]byte(`{"version":{"number":"7.17.0"},"tagline":"You Know, for Search"}`))
	}))
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			mu.Lock()
			closedConns++
			mu.Unlock()
		}
	}
	srv.Start()
	t.Cleanup(srv.Close)
	return srv, func() int {
		mu.Lock()
		defer mu.Unlock()
		return closedConns
	}
}

// warmIdleConn 发一次读完 body 的请求,让连接留在 transport 的空闲池里。
// (探测请求本身不排干 body,连接会被直接丢弃,观察不到 keep-alive。)
func warmIdleConn(t *testing.T, client *elastic.Client) {
	t.Helper()
	resp, err := esapi.InfoRequest{}.Do(context.Background(), client)
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, resp.Body)
	require.NoError(t, resp.Body.Close())
}

// go-elasticsearch 的 Client 没有 Close();不主动 CloseIdleConnections,空闲的
// keep-alive 连接会一直挂到 IdleConnTimeout(90s)。测试连接是一次性的,必须立刻释放。
func TestDialElasticsearch_CloseIdleReleasesConnection(t *testing.T) {
	srv, closedConns := esInfoServer(t)

	client, closeIdle, err := DialElasticsearch(context.Background(),
		&asset_entity.Asset{ID: 1, Type: asset_entity.AssetTypeElasticsearch},
		&asset_entity.ElasticsearchConfig{URLs: []string{srv.URL}}, "", nil)
	require.NoError(t, err)
	require.NotNil(t, client)
	require.NotNil(t, closeIdle, "一次性拨号必须交回释放句柄")

	warmIdleConn(t, client)
	before := closedConns()

	closeIdle()
	require.Eventually(t, func() bool { return closedConns() > before }, 2*time.Second, 20*time.Millisecond,
		"closeIdle 必须真的关闭底层空闲连接,而不是等 GC")
}

// 拨号失败(探测 5xx)时也必须释放已经建立的连接,否则每次失败重试都漏一条。
func TestDialElasticsearch_ClosesIdleOnProbeFailure(t *testing.T) {
	var mu sync.Mutex
	closed := 0
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			mu.Lock()
			closed++
			mu.Unlock()
		}
	}
	srv.Start()
	defer srv.Close()

	_, _, err := DialElasticsearch(context.Background(),
		&asset_entity.Asset{ID: 1, Type: asset_entity.AssetTypeElasticsearch},
		&asset_entity.ElasticsearchConfig{URLs: []string{srv.URL}}, "", nil)
	require.Error(t, err, "5xx 探测必须失败")

	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return closed >= 1
	}, 2*time.Second, 20*time.Millisecond, "失败路径也必须释放连接")
}

// 池化路径:Acquire 之后 CloseAsset 必须触发 closeIdle,而不是把 entry 丢给 GC。
func TestElasticsearchClientManager_CloseAssetReleasesTransport(t *testing.T) {
	srv, closedConns := esInfoServer(t)
	m := NewElasticsearchClientManager(nil)

	asset := &asset_entity.Asset{ID: 42, Type: asset_entity.AssetTypeElasticsearch}
	cfg := &asset_entity.ElasticsearchConfig{URLs: []string{srv.URL}}

	client, release, err := m.Acquire(context.Background(), asset, cfg, "")
	require.NoError(t, err)
	warmIdleConn(t, client)
	release()

	before := closedConns()
	m.CloseAsset(42)
	require.Eventually(t, func() bool { return closedConns() > before }, 2*time.Second, 20*time.Millisecond,
		"CloseAsset 必须释放底层连接")
}

// entry 仍被借出时 CloseAsset 只打标记;最后一个 release 才真正关闭。
func TestElasticsearchClientManager_ClosesAfterLastRelease(t *testing.T) {
	srv, closedConns := esInfoServer(t)
	m := NewElasticsearchClientManager(nil)

	asset := &asset_entity.Asset{ID: 7, Type: asset_entity.AssetTypeElasticsearch}
	cfg := &asset_entity.ElasticsearchConfig{URLs: []string{srv.URL}}

	client, release, err := m.Acquire(context.Background(), asset, cfg, "")
	require.NoError(t, err)
	warmIdleConn(t, client)

	before := closedConns()
	m.CloseAsset(7)
	assert.Equal(t, before, closedConns(), "还有引用在借出时不得断链")

	release()
	require.Eventually(t, func() bool { return closedConns() > before }, 2*time.Second, 20*time.Millisecond,
		"最后一个 release 必须触发关闭")
}

// TTL 过期与配置变更驱逐同样要走关闭路径。
func TestElasticsearchClientManager_EvictionReleasesTransport(t *testing.T) {
	srv, closedConns := esInfoServer(t)
	m := NewElasticsearchClientManager(nil)

	asset := &asset_entity.Asset{ID: 3, Type: asset_entity.AssetTypeElasticsearch}
	cfg := &asset_entity.ElasticsearchConfig{URLs: []string{srv.URL}}

	client, release, err := m.Acquire(context.Background(), asset, cfg, "")
	require.NoError(t, err)
	warmIdleConn(t, client)
	release()
	before := closedConns()

	// 换认证方式 -> fingerprint 变化 -> 旧 entry 在下一次 Acquire 时被驱逐。
	cfg2 := &asset_entity.ElasticsearchConfig{URLs: []string{srv.URL}, AuthType: asset_entity.ElasticAuthBasic, Username: "u"}
	_, release2, err := m.Acquire(context.Background(), asset, cfg2, "pw")
	require.NoError(t, err)
	release2()

	require.Eventually(t, func() bool { return closedConns() > before }, 2*time.Second, 20*time.Millisecond,
		"配置变更驱逐旧 entry 时必须释放其连接")

	m.Close()
}

// Close() 关闭全部 entry。
func TestElasticsearchClientManager_CloseReleasesAll(t *testing.T) {
	srv, closedConns := esInfoServer(t)
	m := NewElasticsearchClientManager(nil)

	for _, id := range []int64{1, 2} {
		client, release, err := m.Acquire(context.Background(),
			&asset_entity.Asset{ID: id, Type: asset_entity.AssetTypeElasticsearch},
			&asset_entity.ElasticsearchConfig{URLs: []string{srv.URL}}, "")
		require.NoError(t, err)
		warmIdleConn(t, client)
		release()
	}
	before := closedConns()

	m.Close()
	require.Eventually(t, func() bool { return closedConns() >= before+2 }, 2*time.Second, 20*time.Millisecond,
		"Close 必须释放所有 entry 的连接")
}

func TestElasticsearchConfigFingerprint_SensitiveToTunnelAndSecret(t *testing.T) {
	base := &asset_entity.ElasticsearchConfig{
		URLs:     []string{"https://es1:9200"},
		AuthType: asset_entity.ElasticAuthBasic,
		Username: "u",
	}
	a := &asset_entity.Asset{ID: 1}
	fp1 := ElasticsearchConfigFingerprint(a, base, "pw1")

	assert.NotEqual(t, fp1, ElasticsearchConfigFingerprint(a, base, "pw2"),
		"密码轮换必须换指纹,否则旧 client 会一直复用旧凭据")

	withTunnel := &asset_entity.Asset{ID: 1, SSHTunnelID: 9}
	assert.NotEqual(t, fp1, ElasticsearchConfigFingerprint(withTunnel, base, "pw1"),
		"隧道变更必须换指纹")

	apikey := *base
	apikey.AuthType = asset_entity.ElasticAuthAPIKey
	assert.NotEqual(t, fp1, ElasticsearchConfigFingerprint(a, &apikey, "pw1"),
		"auth_type 变更必须换指纹")
}
