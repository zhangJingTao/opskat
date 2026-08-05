package elasticsearch_svc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	elastic "github.com/elastic/go-elasticsearch/v7"
	"github.com/elastic/go-elasticsearch/v7/esapi"

	"github.com/opskat/opskat/internal/model/entity/asset_entity"
)

// SearchDocuments 对单索引执行最简 _search(query_string=Query 或 match_all)。
// Query 为空时退化为 match_all。前端可二次执行更复杂 _search 走 /<index>/_search 接口。
func (s *Service) SearchDocuments(ctx context.Context, req SearchDocumentsRequest) (SearchDocumentsResponse, error) {
	if strings.TrimSpace(req.Index) == "" {
		return SearchDocumentsResponse{}, fmt.Errorf("索引名不能为空")
	}
	size := req.Size
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	resp := SearchDocumentsResponse{
		Index: req.Index,
		From:  req.From,
		Size:  size,
	}
	err := s.withClient(ctx, req.AssetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		query := map[string]any{}
		if strings.TrimSpace(req.Query) == "" {
			query["query"] = map[string]any{"match_all": map[string]any{}}
		} else {
			query["query"] = map[string]any{
				"query_string": map[string]any{
					"query":            req.Query,
					"default_operator": "AND",
				},
			}
		}
		query["from"] = req.From
		query["size"] = size
		body, _ := json.Marshal(query)
		r, err := c.Search(
			c.Search.WithContext(ctx),
			c.Search.WithIndex(req.Index),
			c.Search.WithBody(bytes.NewReader(body)),
			c.Search.WithTrackTotalHits(true),
		)
		if err != nil {
			return fmt.Errorf("search 失败: %w", err)
		}
		raw, err := dumpBody(r)
		if err != nil {
			resp.Error = err.Error()
			return nil
		}
		var parsed struct {
			Hits struct {
				Total struct {
					Value int64 `json:"value"`
				} `json:"total"`
				Hits []json.RawMessage `json:"hits"`
			} `json:"hits"`
		}
		if err := json.Unmarshal(raw, &parsed); err == nil {
			resp.Total = parsed.Hits.Total.Value
			resp.Hits = parsed.Hits.Hits
		}
		return nil
	})
	return resp, err
}

// IndexDocument 插入/替换一条文档。可选 ID(为空则由 ES 生成)。
func (s *Service) IndexDocument(ctx context.Context, req IndexDocumentRequest) (IndexDocumentResponse, error) {
	if strings.TrimSpace(req.Index) == "" {
		return IndexDocumentResponse{}, fmt.Errorf("索引名不能为空")
	}
	if len(req.Doc) == 0 {
		return IndexDocumentResponse{}, fmt.Errorf("文档体不能为空")
	}
	out := IndexDocumentResponse{Index: req.Index}
	err := s.withClient(ctx, req.AssetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		r, err := doIndex(c, ctx, req)
		if err != nil {
			return fmt.Errorf("index 失败: %w", err)
		}
		defer r.Body.Close()
		if err := parseESError("index", r); err != nil {
			return err
		}
		var body struct {
			ID     string `json:"_id"`
			Result string `json:"result"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
			out.ID = body.ID
			out.Result = body.Result
		}
		return nil
	})
	return out, err
}

// doIndex 执行 IndexDocument 实际请求,集中处理带 ID 与不带 ID 两种分支。
func doIndex(c *elastic.Client, ctx context.Context, req IndexDocumentRequest) (*esapi.Response, error) {
	if strings.TrimSpace(req.ID) != "" {
		return c.Index(
			req.Index,
			bytes.NewReader(req.Doc),
			c.Index.WithContext(ctx),
			c.Index.WithDocumentID(req.ID),
			c.Index.WithRefresh("false"),
		)
	}
	return c.Index(
		req.Index,
		bytes.NewReader(req.Doc),
		c.Index.WithContext(ctx),
		c.Index.WithRefresh("false"),
	)
}
