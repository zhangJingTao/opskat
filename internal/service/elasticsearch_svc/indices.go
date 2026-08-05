package elasticsearch_svc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	elastic "github.com/elastic/go-elasticsearch/v7"
	"github.com/elastic/go-elasticsearch/v7/esapi"

	"github.com/opskat/opskat/internal/model/entity/asset_entity"
)

// ClusterOverview 通过 _cluster/health + _cat/indices 聚合得到。
func (s *Service) ClusterOverview(ctx context.Context, assetID int64) (ClusterOverview, error) {
	overview := ClusterOverview{AssetID: assetID}
	err := s.withClient(ctx, assetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		healthResp, err := c.Cluster.Health(c.Cluster.Health.WithContext(ctx))
		if err != nil {
			return fmt.Errorf("cluster.health 失败: %w", err)
		}
		var health struct {
			ClusterName    string `json:"cluster_name"`
			Status         string `json:"status"`
			NumberOfNodes  int    `json:"number_of_nodes"`
			ActiveShards   int    `json:"active_shards"`
		}
		if err := readJSON(healthResp, &health); err != nil {
			return fmt.Errorf("解析 cluster.health 失败: %w", err)
		}
		overview.ClusterName = health.ClusterName
		overview.Status = health.Status
		overview.NodeCount = health.NumberOfNodes
		overview.ActiveShards = health.ActiveShards

		// _cat/indices?h=index 给一次到位列出全部索引
		catResp, err := c.Cat.Indices(
			c.Cat.Indices.WithContext(ctx),
			c.Cat.Indices.WithFormat("json"),
			c.Cat.Indices.WithH("index"),
		)
		if err == nil {
			var rows []map[string]string
			if err := readJSON(catResp, &rows); err == nil {
				for _, r := range rows {
					name := strings.TrimSpace(r["index"])
					if name != "" {
						overview.IndexCount++
					}
				}
			}
		}
		return nil
	})
	return overview, err
}

// ListIndices 通过 _cat/indices 拉详细数据,前端无需再次请求 stat。
func (s *Service) ListIndices(ctx context.Context, req ListIndicesRequest) (ListIndicesResponse, error) {
	resp := ListIndicesResponse{Page: req.Page, PageSize: req.PageSize}
	if req.PageSize <= 0 {
		req.PageSize = 50
	}
	if req.Page < 1 {
		req.Page = 1
	}
	err := s.withClient(ctx, req.AssetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		fields := []string{"index", "health", "status", "docs.count", "store.size", "pri", "rep"}
		catResp, err := c.Cat.Indices(
			c.Cat.Indices.WithContext(ctx),
			c.Cat.Indices.WithFormat("json"),
			c.Cat.Indices.WithH(strings.Join(fields, ",")),
		)
		if err != nil {
			return fmt.Errorf("cat indices 失败: %w", err)
		}
		var rows []map[string]string
		if err := readJSON(catResp, &rows); err != nil {
			return fmt.Errorf("解析 cat indices 失败: %w", err)
		}
		var all []IndexSummary
		for _, row := range rows {
			name := strings.TrimSpace(row["index"])
			if name == "" {
				continue
			}
			all = append(all, IndexSummary{
				Name:         name,
				Health:       strings.TrimSpace(row["health"]),
				Status:       strings.TrimSpace(row["status"]),
				DocCount:     parseInt64(row["docs.count"]),
				StoreSize:    strings.TrimSpace(row["store.size"]),
				PrimaryShards: parseInt(row["pri"]),
				ReplicaShards: parseInt(row["rep"]),
				IsSystem:     strings.HasPrefix(name, "."),
			})
		}
		if req.Search != "" {
			filter := strings.ToLower(strings.TrimSpace(req.Search))
			filtered := all[:0]
			for _, i := range all {
				if strings.Contains(strings.ToLower(i.Name), filter) {
					filtered = append(filtered, i)
				}
			}
			all = filtered
		}
		sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })
		resp.Total = len(all)
		start := (req.Page - 1) * req.PageSize
		if start > resp.Total {
			start = resp.Total
		}
		end := start + req.PageSize
		if end > resp.Total {
			end = resp.Total
		}
		resp.Indices = all[start:end]
		return nil
	})
	return resp, err
}

// GetIndex 拉取 settings + mappings + aliases。
func (s *Service) GetIndex(ctx context.Context, assetID int64, name string) (IndexDetail, error) {
	if strings.TrimSpace(name) == "" {
		return IndexDetail{}, fmt.Errorf("索引名不能为空")
	}
	detail := IndexDetail{Name: name}
	err := s.withClient(ctx, assetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		resp, err := c.Indices.Get(
			[]string{name},
			c.Indices.Get.WithContext(ctx),
		)
		if err != nil {
			return fmt.Errorf("indices.get 失败: %w", err)
		}
		body, err := dumpBody(resp)
		if err != nil {
			return fmt.Errorf("indices.get 失败: %w", err)
		}
		// body 形如 {"<name>": {"aliases": {...}, "mappings": {...}, "settings": {...}}}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(body, &raw); err == nil {
			if v, ok := raw[name]; ok {
				var inner struct {
					Aliases map[string]json.RawMessage `json:"aliases"`
					Mappings json.RawMessage          `json:"mappings"`
					Settings json.RawMessage          `json:"settings"`
				}
				if err := json.Unmarshal(v, &inner); err == nil {
					detail.Settings = inner.Settings
					detail.Mappings = inner.Mappings
					for alias := range inner.Aliases {
						detail.Aliases = append(detail.Aliases, alias)
					}
					sort.Strings(detail.Aliases)
				}
			}
		}
		return nil
	})
	return detail, err
}

func (s *Service) CreateIndex(ctx context.Context, req CreateIndexRequest) (IndexOperationResponse, error) {
	if strings.TrimSpace(req.Name) == "" {
		return IndexOperationResponse{}, fmt.Errorf("索引名不能为空")
	}
	if req.Shards <= 0 {
		req.Shards = 1
	}
	if req.Replicas < 0 {
		req.Replicas = 0
	}
	out := IndexOperationResponse{Index: req.Name}
	err := s.withClient(ctx, req.AssetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		body := map[string]any{
			"settings": map[string]any{
				"number_of_shards":   req.Shards,
				"number_of_replicas": req.Replicas,
			},
		}
		b, _ := json.Marshal(body)
		resp, err := c.Indices.Create(
			req.Name,
			c.Indices.Create.WithContext(ctx),
			c.Indices.Create.WithBody(bytes.NewReader(b)),
		)
		if err != nil {
			return fmt.Errorf("indices.create 失败: %w", err)
		}
		if err := parseESError("indices.create", resp); err != nil {
			return err
		}
		out.Message = fmt.Sprintf("已创建索引 %s (%d shards / %d replicas)", req.Name, req.Shards, req.Replicas)
		return nil
	})
	if err != nil {
		return out, err
	}
	return out, nil
}

func (s *Service) DeleteIndex(ctx context.Context, assetID int64, name string) (IndexOperationResponse, error) {
	if strings.TrimSpace(name) == "" {
		return IndexOperationResponse{}, fmt.Errorf("索引名不能为空")
	}
	out := IndexOperationResponse{Index: name}
	err := s.withClient(ctx, assetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		resp, err := c.Indices.Delete(
			[]string{name},
			c.Indices.Delete.WithContext(ctx),
			c.Indices.Delete.WithIgnoreUnavailable(false),
		)
		if err != nil {
			return fmt.Errorf("indices.delete 失败: %w", err)
		}
		if err := parseESError("indices.delete", resp); err != nil {
			return err
		}
		out.Message = fmt.Sprintf("已删除索引 %s", name)
		return nil
	})
	return out, err
}

// 引用避免未使用警告
var _ = esapi.IndicesCreateRequest{}

// 工具函数:把字符串 int / int64 解析容忍式 — _cat/indices 可能返回 "-"
func parseInt(s string) int {
	if s == "" || s == "-" {
		return 0
	}
	var n int
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func parseInt64(s string) int64 {
	if s == "" || s == "-" {
		return 0
	}
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int64(c-'0')
	}
	return n
}
