package elasticsearch

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/opskat/opskat/internal/app/i18n"
	"github.com/opskat/opskat/internal/model/entity/asset_entity"
	"github.com/opskat/opskat/internal/service/elasticsearch_svc"
)

// testConnection 测试一份未保存的 ES 配置;经 conntest 注册表由 System.TestAssetConnection 分发。
func (e *Elasticsearch) testConnection(ctx context.Context, configJSON string, plainPassword string) error {
	var cfg asset_entity.ElasticsearchConfig
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return fmt.Errorf("配置解析失败: %w", err)
	}
	return e.service.TestConnection(ctx, &cfg, plainPassword, 0)
}

func (e *Elasticsearch) ElasticsearchClusterOverview(assetID int64) (elasticsearch_svc.ClusterOverview, error) {
	return e.service.ClusterOverview(i18n.Ctx(e.ctx, e.lang.Lang()), assetID)
}

func (e *Elasticsearch) ElasticsearchListIndices(req elasticsearch_svc.ListIndicesRequest) (elasticsearch_svc.ListIndicesResponse, error) {
	return e.service.ListIndices(i18n.Ctx(e.ctx, e.lang.Lang()), req)
}

func (e *Elasticsearch) ElasticsearchGetIndex(assetID int64, name string) (elasticsearch_svc.IndexDetail, error) {
	return e.service.GetIndex(i18n.Ctx(e.ctx, e.lang.Lang()), assetID, name)
}

func (e *Elasticsearch) ElasticsearchCreateIndex(req elasticsearch_svc.CreateIndexRequest) (elasticsearch_svc.IndexOperationResponse, error) {
	return e.service.CreateIndex(i18n.Ctx(e.ctx, e.lang.Lang()), req)
}

func (e *Elasticsearch) ElasticsearchDeleteIndex(assetID int64, name string) (elasticsearch_svc.IndexOperationResponse, error) {
	return e.service.DeleteIndex(i18n.Ctx(e.ctx, e.lang.Lang()), assetID, name)
}

func (e *Elasticsearch) ElasticsearchSearchDocuments(req elasticsearch_svc.SearchDocumentsRequest) (elasticsearch_svc.SearchDocumentsResponse, error) {
	return e.service.SearchDocuments(i18n.Ctx(e.ctx, e.lang.Lang()), req)
}

func (e *Elasticsearch) ElasticsearchIndexDocument(req elasticsearch_svc.IndexDocumentRequest) (elasticsearch_svc.IndexDocumentResponse, error) {
	return e.service.IndexDocument(i18n.Ctx(e.ctx, e.lang.Lang()), req)
}

func (e *Elasticsearch) ElasticsearchListNodes(assetID int64) (elasticsearch_svc.ListNodesResponse, error) {
	return e.service.Nodes(i18n.Ctx(e.ctx, e.lang.Lang()), assetID)
}

func (e *Elasticsearch) ElasticsearchListAliases(assetID int64) (elasticsearch_svc.ListAliasesResponse, error) {
	return e.service.ListAliases(i18n.Ctx(e.ctx, e.lang.Lang()), assetID)
}

func (e *Elasticsearch) ElasticsearchDeleteAlias(req elasticsearch_svc.DeleteAliasRequest) error {
	return e.service.DeleteAlias(i18n.Ctx(e.ctx, e.lang.Lang()), req)
}

func (e *Elasticsearch) ElasticsearchListIndexTemplates(assetID int64) (elasticsearch_svc.ListIndexTemplatesResponse, error) {
	return e.service.ListIndexTemplates(i18n.Ctx(e.ctx, e.lang.Lang()), assetID)
}

func (e *Elasticsearch) ElasticsearchListILMPolicies(assetID int64) (elasticsearch_svc.ListILMPoliciesResponse, error) {
	return e.service.ListILMPolicies(i18n.Ctx(e.ctx, e.lang.Lang()), assetID)
}

func (e *Elasticsearch) ElasticsearchListSnapshotRepositories(assetID int64) (elasticsearch_svc.ListSnapshotRepositoriesResponse, error) {
	return e.service.ListSnapshotRepositories(i18n.Ctx(e.ctx, e.lang.Lang()), assetID)
}

func (e *Elasticsearch) ElasticsearchListTasks(assetID int64) (elasticsearch_svc.ListTasksResponse, error) {
	return e.service.ListTasks(i18n.Ctx(e.ctx, e.lang.Lang()), assetID)
}

func (e *Elasticsearch) ElasticsearchCancelTask(req elasticsearch_svc.CancelTaskRequest) error {
	return e.service.CancelTask(i18n.Ctx(e.ctx, e.lang.Lang()), req)
}

func (e *Elasticsearch) ElasticsearchBulk(req elasticsearch_svc.BulkRequest) (elasticsearch_svc.BulkResponse, error) {
	return e.service.Bulk(i18n.Ctx(e.ctx, e.lang.Lang()), req)
}

func (e *Elasticsearch) ElasticsearchRefreshIndex(req elasticsearch_svc.IndexActionRequest) error {
	return e.service.RefreshIndex(i18n.Ctx(e.ctx, e.lang.Lang()), req)
}

func (e *Elasticsearch) ElasticsearchFlushIndex(req elasticsearch_svc.IndexActionRequest) error {
	return e.service.FlushIndex(i18n.Ctx(e.ctx, e.lang.Lang()), req)
}

func (e *Elasticsearch) ElasticsearchCloseIndex(req elasticsearch_svc.IndexActionRequest) error {
	return e.service.CloseIndex(i18n.Ctx(e.ctx, e.lang.Lang()), req)
}

func (e *Elasticsearch) ElasticsearchOpenIndex(req elasticsearch_svc.IndexActionRequest) error {
	return e.service.OpenIndex(i18n.Ctx(e.ctx, e.lang.Lang()), req)
}
