package elasticsearch_svc

import (
	"context"
	"encoding/json"
	"fmt"

	elastic "github.com/elastic/go-elasticsearch/v7"

	"github.com/opskat/opskat/internal/model/entity/asset_entity"
)

// Nodes 通过 _nodes/stats?level=node 拉节点运行时指标,JVM / heap / indices / fs。
// 输出对 Kafka 的 ClusterNode 形态做了最小扩展:HeapPercent / Role 来自 nodes stats。
func (s *Service) Nodes(ctx context.Context, assetID int64) (ListNodesResponse, error) {
	resp := ListNodesResponse{}
	err := s.withClient(ctx, assetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		r, err := c.Nodes.Stats(
			c.Nodes.Stats.WithContext(ctx),
			c.Nodes.Stats.WithLevel("node"),
		)
		if err != nil {
			return fmt.Errorf("nodes.stats 失败: %w", err)
		}
		body, err := dumpBody(r)
		if err != nil {
			return fmt.Errorf("nodes.stats 失败: %w", err)
		}
		var raw struct {
			Nodes map[string]struct {
				Name  string `json:"name"`
				Host  string `json:"host"`
				Roles []string `json:"roles"`
				JVM   struct {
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
		if err := json.Unmarshal(body, &raw); err != nil {
			return fmt.Errorf("解析 nodes.stats 失败: %w", err)
		}
		for id, n := range raw.Nodes {
			role := ""
			if len(n.Roles) > 0 {
				role = n.Roles[0]
			}
			resp.Nodes = append(resp.Nodes, ClusterNode{
				NodeID:          id,
				Name:            n.Name,
				Host:            n.Host,
				Role:            role,
				HeapUsedPercent: int(n.JVM.Mem.HeapUsedPercent),
				DiskTotalBytes:  n.FS.Total.Bytes,
				DocsOnNode:      n.Indices.Docs.Count,
			})
		}
		return nil
	})
	return resp, err
}

type ListNodesResponse struct {
	Nodes []ClusterNode `json:"nodes"`
}
