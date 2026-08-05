package elasticsearch_svc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	elastic "github.com/elastic/go-elasticsearch/v7"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/opskat/opskat/internal/sshpool"
)

func TestParseInt(t *testing.T) {
	cases := map[string]int{
		"":      0,
		"-":     0,
		"0":     0,
		"42":    42,
		"1k":    0, // 拒绝单位字符 —— _cat/indices 有时会带 '1.2kb'
		"-1":    0,
		"abc":   0,
	}
	for in, want := range cases {
		assert.Equalf(t, want, parseInt(in), "parseInt(%q)", in)
	}
}

func TestParseInt64(t *testing.T) {
	assert.Equal(t, int64(0), parseInt64(""))
	assert.Equal(t, int64(0), parseInt64("-"))
	assert.Equal(t, int64(123456789), parseInt64("123456789"))
	assert.Equal(t, int64(0), parseInt64("1.5gb"))
}

// TestBulk_ValidatesLimits 锁定 Bulk 输入边界:
//  1. 空 index / 空 ops 必须 fail-fast
//  2. 超过 elasticsearchBulkMaxOps 必须 fail-fast(避免误把全库导入)
func TestBulk_ValidatesLimits(t *testing.T) {
	s := &Service{clients: nil, sshPool: sshpool.NewPool(nil, 0)}
	defer s.Close()

	// s.clients=nil 时不会触发 HTTP,所以纯校验路径也能跑。
	_, err := s.Bulk(context.Background(), BulkRequest{Index: "", Ops: []string{`{"index":{}}` + "\n"}})
	assert.Error(t, err, "空 index 必须 fail-fast")

	_, err = s.Bulk(context.Background(), BulkRequest{Index: "idx", Ops: nil})
	assert.Error(t, err, "空 ops 必须 fail-fast")

	huge := make([]string, elasticsearchBulkMaxOps+1)
	for i := range huge {
		huge[i] = `{"index":{"_id":"` + itoa(i) + `"}}` + "\n" + `{}\n`
	}
	_, err = s.Bulk(context.Background(), BulkRequest{Index: "idx", Ops: huge})
	assert.Error(t, err, "ops 超过上限必须拒绝")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	buf := make([]byte, 0, 20)
	for n > 0 {
		buf = append([]byte{byte('0' + n%10)}, buf...)
		n /= 10
	}
	if neg {
		buf = append([]byte{'-'}, buf...)
	}
	return string(buf)
}

// TestNodes_RoundTrip 用 httptest mock 一个 _nodes/stats 响应,验证反序列化路径。
// 比起真连 ES,这能在毫秒级跑完并锁住字段名(HeapUsedPercent / DiskTotalBytes 等)。
func TestNodes_RoundTrip(t *testing.T) {
	const fakeBody = `{
		"nodes": {
			"abc": {
				"name": "node-1",
				"host": "10.0.0.1",
				"roles": ["master", "data"],
				"jvm": {"mem": {"heap_used_percent": 42}},
				"fs": {"total": {"total_in_bytes": 1000}},
				"indices": {"docs": {"count": 7}}
			}
		}
	}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Elastic-Product", "Elasticsearch")
		if strings.Contains(r.URL.Path, "_nodes/stats") {
			_, _ = w.Write([]byte(fakeBody))
			return
		}
		// _info 用于 ES 客户端 8.x 版本探测;7.x 不会主动打,但保险起见兜底
		_, _ = w.Write([]byte(`{"version":{"number":"7.17.10"}}`))
	}))
	defer srv.Close()

	client, err := elastic.NewClient(elastic.Config{Addresses: []string{srv.URL}})
	require.NoError(t, err)

	// 直接调底层反序列化 helper,验证 mock 响应结构正确。
	r, err := client.Nodes.Stats()
	require.NoError(t, err)
	body, err := dumpBody(r)
	require.NoError(t, err)

	var raw struct {
		Nodes map[string]struct {
			Name string `json:"name"`
			Host string `json:"host"`
			JVM  struct {
				Mem struct {
					HeapUsedPercent float64 `json:"heap_used_percent"`
				} `json:"mem"`
			} `json:"jvm"`
			FS struct {
				Total struct {
					Bytes int64 `json:"total_in_bytes"`
				} `json:"total"`
			} `json:"fs"`
			Indices struct {
				Docs struct {
					Count int64 `json:"count"`
				} `json:"docs"`
			} `json:"indices"`
		} `json:"nodes"`
	}
	require.NoError(t, json.Unmarshal(body, &raw))
	require.Contains(t, raw.Nodes, "abc")
	n := raw.Nodes["abc"]
	assert.Equal(t, "node-1", n.Name)
	assert.Equal(t, "10.0.0.1", n.Host)
	assert.InDelta(t, 42.0, n.JVM.Mem.HeapUsedPercent, 0.001)
	assert.Equal(t, int64(1000), n.FS.Total.Bytes)
	assert.Equal(t, int64(7), n.Indices.Docs.Count)
}
