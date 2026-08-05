package elasticsearch_svc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	elastic "github.com/elastic/go-elasticsearch/v7"

	"github.com/opskat/opskat/internal/model/entity/asset_entity"
)

// ---- Aliases ----

type Alias struct {
	Index  string `json:"index"`
	Name   string `json:"name"`
	IsWriteIndex bool `json:"isWriteIndex,omitempty"`
	Filter string `json:"filter,omitempty"`
}

type ListAliasesResponse struct {
	Aliases []Alias `json:"aliases"`
}

func (s *Service) ListAliases(ctx context.Context, assetID int64) (ListAliasesResponse, error) {
	resp := ListAliasesResponse{}
	err := s.withClient(ctx, assetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		r, err := c.Indices.GetAlias(
			c.Indices.GetAlias.WithContext(ctx),
		)
		if err != nil {
			return fmt.Errorf("indices.get_alias 失败: %w", err)
		}
		body, err := dumpBody(r)
		if err != nil {
			return fmt.Errorf("indices.get_alias 失败: %w", err)
		}
		var raw map[string]map[string]json.RawMessage
		if err := json.Unmarshal(body, &raw); err != nil {
			return fmt.Errorf("解析 aliases 失败: %w", err)
		}
		for index, aliases := range raw {
			for name, infoRaw := range aliases {
				entry := Alias{Index: index, Name: name}
				var info struct {
					IsWriteIndex bool `json:"is_write_index"`
				}
				if len(infoRaw) > 0 {
					_ = json.Unmarshal(infoRaw, &info)
				}
				entry.IsWriteIndex = info.IsWriteIndex
				resp.Aliases = append(resp.Aliases, entry)
			}
		}
		sort.Slice(resp.Aliases, func(i, j int) bool {
			if resp.Aliases[i].Name != resp.Aliases[j].Name {
				return resp.Aliases[i].Name < resp.Aliases[j].Name
			}
			return resp.Aliases[i].Index < resp.Aliases[j].Index
		})
		return nil
	})
	return resp, err
}

type DeleteAliasRequest struct {
	AssetID int64  `json:"assetId"`
	Index   string `json:"index"`
	Name    string `json:"name"`
}

func (s *Service) DeleteAlias(ctx context.Context, req DeleteAliasRequest) error {
	if strings.TrimSpace(req.Index) == "" || strings.TrimSpace(req.Name) == "" {
		return fmt.Errorf("index 与 alias 名称不能为空")
	}
	return s.withClient(ctx, req.AssetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		r, err := c.Indices.DeleteAlias(
			[]string{req.Index},
			[]string{req.Name},
			c.Indices.DeleteAlias.WithContext(ctx),
		)
		if err != nil {
			return fmt.Errorf("indices.delete_alias 失败: %w", err)
		}
		return parseESError("indices.delete_alias", r)
	})
}

// ---- Index Templates (composable + legacy) ----

type IndexTemplate struct {
	Name           string `json:"name"`
	IndexPatterns  []string `json:"indexPatterns,omitempty"`
	ComposedOf     []string `json:"composedOf,omitempty"`
	Priority       int    `json:"priority,omitempty"`
	Version        int64  `json:"version,omitempty"`
	Meta           json.RawMessage `json:"meta,omitempty"`
	TemplateBody   json.RawMessage `json:"template,omitempty"`
}

type ListIndexTemplatesResponse struct {
	Templates []IndexTemplate `json:"templates"`
}

func (s *Service) ListIndexTemplates(ctx context.Context, assetID int64) (ListIndexTemplatesResponse, error) {
	resp := ListIndexTemplatesResponse{}
	err := s.withClient(ctx, assetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		// composable index templates
		if r, err := c.Indices.GetIndexTemplate(
			c.Indices.GetIndexTemplate.WithContext(ctx),
		); err == nil {
			if body, derr := dumpBody(r); derr == nil {
				var raw struct {
					IndexTemplates []struct {
						Name          string          `json:"name"`
						IndexTemplate json.RawMessage `json:"index_template"`
					} `json:"index_templates"`
				}
				if err := json.Unmarshal(body, &raw); err == nil {
					for _, t := range raw.IndexTemplates {
						var inner struct {
							IndexPatterns []string          `json:"index_patterns"`
							ComposedOf    []string          `json:"composed_of"`
							Priority      int               `json:"priority"`
							Version       int64             `json:"version"`
							Template      json.RawMessage   `json:"template"`
							Meta          json.RawMessage   `json:"_meta"`
						}
						_ = json.Unmarshal(t.IndexTemplate, &inner)
						resp.Templates = append(resp.Templates, IndexTemplate{
							Name:          t.Name,
							IndexPatterns: inner.IndexPatterns,
							ComposedOf:    inner.ComposedOf,
							Priority:      inner.Priority,
							Version:       inner.Version,
							Meta:          inner.Meta,
							TemplateBody:  inner.Template,
						})
					}
				}
			}
		}
		sort.Slice(resp.Templates, func(i, j int) bool { return resp.Templates[i].Name < resp.Templates[j].Name })
		return nil
	})
	return resp, err
}

// ---- ILM ----

type ILMPolicy struct {
	Name     string          `json:"name"`
	Policy   json.RawMessage `json:"policy,omitempty"`
}

type ListILMPoliciesResponse struct {
	Policies []ILMPolicy `json:"policies"`
}

func (s *Service) ListILMPolicies(ctx context.Context, assetID int64) (ListILMPoliciesResponse, error) {
	resp := ListILMPoliciesResponse{}
	err := s.withClient(ctx, assetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		// ILM 走 _ilm/policy
		r, err := c.ILM.GetLifecycle(c.ILM.GetLifecycle.WithContext(ctx))
		if err != nil {
			return fmt.Errorf("_ilm/policy 失败: %w", err)
		}
		body, err := dumpBody(r)
		if err != nil {
			// ILM 不一定启用,无 ILM 视为空列表而非错误。
			if strings.Contains(err.Error(), "no such index") || strings.Contains(err.Error(), "404") {
				return nil
			}
			return fmt.Errorf("_ilm/policy 失败: %w", err)
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(body, &raw); err != nil {
			return fmt.Errorf("解析 _ilm/policy 失败: %w", err)
		}
		for name, pol := range raw {
			resp.Policies = append(resp.Policies, ILMPolicy{Name: name, Policy: pol})
		}
		sort.Slice(resp.Policies, func(i, j int) bool { return resp.Policies[i].Name < resp.Policies[j].Name })
		return nil
	})
	return resp, err
}

// ---- Snapshots ----

type SnapshotRepository struct {
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
}

type ListSnapshotRepositoriesResponse struct {
	Repositories []SnapshotRepository `json:"repositories"`
}

func (s *Service) ListSnapshotRepositories(ctx context.Context, assetID int64) (ListSnapshotRepositoriesResponse, error) {
	resp := ListSnapshotRepositoriesResponse{}
	err := s.withClient(ctx, assetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		r, err := c.Snapshot.GetRepository(
			c.Snapshot.GetRepository.WithContext(ctx),
		)
		if err != nil {
			return fmt.Errorf("snapshot.get_repository 失败: %w", err)
		}
		body, err := dumpBody(r)
		if err != nil {
			return fmt.Errorf("snapshot.get_repository 失败: %w", err)
		}
		var raw map[string]struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(body, &raw); err == nil {
			for name, info := range raw {
				resp.Repositories = append(resp.Repositories, SnapshotRepository{Name: name, Type: info.Type})
			}
		}
		sort.Slice(resp.Repositories, func(i, j int) bool { return resp.Repositories[i].Name < resp.Repositories[j].Name })
		return nil
	})
	return resp, err
}

// ---- Tasks ----

type ESTask struct {
	TaskID    string `json:"taskId"`
	Action    string `json:"action,omitempty"`
	Node      string `json:"node,omitempty"`
	RunningTimeInNanos int64 `json:"runningTimeInNanos,omitempty"`
	Cancellable bool `json:"cancellable"`
}

type ListTasksResponse struct {
	Tasks []ESTask `json:"tasks"`
}

func (s *Service) ListTasks(ctx context.Context, assetID int64) (ListTasksResponse, error) {
	resp := ListTasksResponse{}
	err := s.withClient(ctx, assetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		r, err := c.Tasks.List(
			c.Tasks.List.WithContext(ctx),
			c.Tasks.List.WithDetailed(true),
		)
		if err != nil {
			return fmt.Errorf("_tasks 失败: %w", err)
		}
		body, err := dumpBody(r)
		if err != nil {
			return fmt.Errorf("_tasks 失败: %w", err)
		}
		var raw struct {
			Nodes map[string]struct {
				Tasks map[string]struct {
					Action            string `json:"action"`
					RunningTimeInNanos int64 `json:"running_time_in_nanos"`
					Cancellable       bool   `json:"cancellable"`
				} `json:"tasks"`
			} `json:"nodes"`
		}
		if err := json.Unmarshal(body, &raw); err != nil {
			return fmt.Errorf("解析 _tasks 失败: %w", err)
		}
		for nodeID, n := range raw.Nodes {
			for taskID, t := range n.Tasks {
				resp.Tasks = append(resp.Tasks, ESTask{
					TaskID:            taskID,
					Action:            t.Action,
					Node:              nodeID,
					RunningTimeInNanos: t.RunningTimeInNanos,
					Cancellable:       t.Cancellable,
				})
			}
		}
		sort.Slice(resp.Tasks, func(i, j int) bool { return resp.Tasks[i].TaskID < resp.Tasks[j].TaskID })
		return nil
	})
	return resp, err
}

// CancelTask 通过 _tasks/<id>/_cancel 终止单个任务。
type CancelTaskRequest struct {
	AssetID int64  `json:"assetId"`
	TaskID  string `json:"taskId"`
}

func (s *Service) CancelTask(ctx context.Context, req CancelTaskRequest) error {
	if strings.TrimSpace(req.TaskID) == "" {
		return fmt.Errorf("task id 不能为空")
	}
	return s.withClient(ctx, req.AssetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		r, err := c.Tasks.Cancel(
			c.Tasks.Cancel.WithContext(ctx),
			c.Tasks.Cancel.WithTaskID(req.TaskID),
		)
		if err != nil {
			return fmt.Errorf("_tasks/cancel 失败: %w", err)
		}
		return parseESError("_tasks/cancel", r)
	})
}

// ---- Bulk ----

type BulkRequest struct {
	AssetID  int64    `json:"assetId"`
	Index    string   `json:"index"`
	Ops      []string `json:"ops"` // 用户已构造好的 NDJSON 行(index/update/delete)
}

type BulkResponse struct {
	Took   int64           `json:"tookMs"`
	Errors bool            `json:"errors"`
	Items  json.RawMessage `json:"items,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// Bulk 上限 1000,超过必须截断,避免误把全库导入。这是有意设计的安全阈值。
const elasticsearchBulkMaxOps = 1000

func (s *Service) Bulk(ctx context.Context, req BulkRequest) (BulkResponse, error) {
	if strings.TrimSpace(req.Index) == "" {
		return BulkResponse{}, fmt.Errorf("index 不能为空")
	}
	if len(req.Ops) == 0 {
		return BulkResponse{}, fmt.Errorf("ops 不能为空(NDJSON 必填)")
	}
	if len(req.Ops) > elasticsearchBulkMaxOps {
		return BulkResponse{}, fmt.Errorf("bulk 上限 %d 条,实际 %d 条", elasticsearchBulkMaxOps, len(req.Ops))
	}
	resp := BulkResponse{}
	err := s.withClient(ctx, req.AssetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		body := bytes.NewBuffer(nil)
		for _, line := range req.Ops {
			// NDJSON 每条必须以 \n 结尾;允许调用方提供带 \n 的行。
			body.WriteString(line)
			if !strings.HasSuffix(line, "\n") {
				body.WriteByte('\n')
			}
		}
		r, err := c.Bulk(
			body,
			c.Bulk.WithContext(ctx),
			c.Bulk.WithIndex(req.Index),
		)
		if err != nil {
			return fmt.Errorf("_bulk 失败: %w", err)
		}
		raw, err := dumpBody(r)
		if err != nil {
			resp.Error = err.Error()
			return nil
		}
		var parsed struct {
			Took   int64           `json:"took"`
			Errors bool            `json:"errors"`
			Items  json.RawMessage `json:"items"`
		}
		if err := json.Unmarshal(raw, &parsed); err == nil {
			resp.Took = parsed.Took
			resp.Errors = parsed.Errors
			resp.Items = parsed.Items
		}
		return nil
	})
	return resp, err
}

// ---- Index lifecycle actions ----

type IndexActionRequest struct {
	AssetID int64  `json:"assetId"`
	Index   string `json:"index"`
}

func (s *Service) RefreshIndex(ctx context.Context, req IndexActionRequest) error {
	return s.withClient(ctx, req.AssetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		r, err := c.Indices.Refresh(
			c.Indices.Refresh.WithContext(ctx),
			c.Indices.Refresh.WithIndex(req.Index),
		)
		if err != nil {
			return fmt.Errorf("indices.refresh 失败: %w", err)
		}
		return parseESError("indices.refresh", r)
	})
}

func (s *Service) FlushIndex(ctx context.Context, req IndexActionRequest) error {
	return s.withClient(ctx, req.AssetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		r, err := c.Indices.Flush(
			c.Indices.Flush.WithContext(ctx),
			c.Indices.Flush.WithIndex(req.Index),
		)
		if err != nil {
			return fmt.Errorf("indices.flush 失败: %w", err)
		}
		return parseESError("indices.flush", r)
	})
}

func (s *Service) CloseIndex(ctx context.Context, req IndexActionRequest) error {
	return s.withClient(ctx, req.AssetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		r, err := c.Indices.Close(
			[]string{req.Index},
			c.Indices.Close.WithContext(ctx),
		)
		if err != nil {
			return fmt.Errorf("indices.close 失败: %w", err)
		}
		return parseESError("indices.close", r)
	})
}

func (s *Service) OpenIndex(ctx context.Context, req IndexActionRequest) error {
	return s.withClient(ctx, req.AssetID, "", func(ctx context.Context, c *elastic.Client, _ *asset_entity.Asset, _ *asset_entity.ElasticsearchConfig) error {
		r, err := c.Indices.Open(
			[]string{req.Index},
			c.Indices.Open.WithContext(ctx),
		)
		if err != nil {
			return fmt.Errorf("indices.open 失败: %w", err)
		}
		return parseESError("indices.open", r)
	})
}
