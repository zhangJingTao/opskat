package helper

import (
	"context"
	"fmt"
	"strings"

	"github.com/opskat/opskat/internal/ai/aictx"
	"github.com/opskat/opskat/internal/service/elasticsearch_svc"
)

// --- Elasticsearch service context ---

type elasticsearchServiceKeyType struct{}

// WithElasticsearchService 将 Elasticsearch 服务注入 context，让 AI handler 在同一次
// AI Send 内复用 client（避免每次工具调用都重新 dial+ping）。
//
// 与 WithKafkaService 同形：nil 直接返回原 ctx。
func WithElasticsearchService(ctx context.Context, svc *elasticsearch_svc.Service) context.Context {
	if svc == nil {
		return ctx
	}
	return context.WithValue(ctx, elasticsearchServiceKeyType{}, svc)
}

func getElasticsearchService(ctx context.Context) *elasticsearch_svc.Service {
	if svc, ok := ctx.Value(elasticsearchServiceKeyType{}).(*elasticsearch_svc.Service); ok {
		return svc
	}
	return nil
}

func elasticsearchServiceFromCtx(ctx context.Context) (*elasticsearch_svc.Service, func()) {
	if svc := getElasticsearchService(ctx); svc != nil {
		return svc, func() {}
	}
	svc := elasticsearch_svc.New(getSSHPool(ctx))
	return svc, svc.Close
}

// --- Handlers ---
//
// 不做权限检查——检查由 handleExec 在调用执行器之前统一完成。

func HandleElasticsearchCluster(ctx context.Context, args map[string]any) (string, error) {
	assetID := aictx.ArgInt64(args, "asset_id")
	operation := NormalizeElasticsearchOperation(aictx.ArgString(args, "operation"), "overview")
	if assetID == 0 {
		return "", fmt.Errorf("missing required parameter: asset_id")
	}
	svc, release := elasticsearchServiceFromCtx(ctx)
	defer release()

	switch operation {
	case "overview":
		result, err := svc.ClusterOverview(ctx, assetID)
		if err != nil {
			return "", err
		}
		return marshalElasticsearchResult(result)
	default:
		return "", fmt.Errorf("unsupported elasticsearch command %q", elasticsearchCommandForm("cluster", operation))
	}
}

func HandleElasticsearchIndex(ctx context.Context, args map[string]any) (string, error) {
	assetID := aictx.ArgInt64(args, "asset_id")
	operation := NormalizeElasticsearchOperation(aictx.ArgString(args, "operation"), "list")
	if assetID == 0 {
		return "", fmt.Errorf("missing required parameter: asset_id")
	}
	svc, release := elasticsearchServiceFromCtx(ctx)
	defer release()

	switch operation {
	case "list":
		req := elasticsearch_svc.ListIndicesRequest{
			AssetID:  assetID,
			Search:   strings.TrimSpace(aictx.ArgString(args, "search")),
			Page:     int(aictx.ArgInt64(args, "page")),
			PageSize: int(aictx.ArgInt64(args, "page_size")),
		}
		result, err := svc.ListIndices(ctx, req)
		if err != nil {
			return "", err
		}
		return marshalElasticsearchResult(result)
	case "get", "describe":
		result, err := svc.GetIndex(ctx, assetID, strings.TrimSpace(aictx.ArgString(args, "index")))
		if err != nil {
			return "", err
		}
		return marshalElasticsearchResult(result)
	case "create":
		req, err := ElasticsearchCreateIndexRequestFromArgs(assetID, args)
		if err != nil {
			return "", err
		}
		result, err := svc.CreateIndex(ctx, req)
		if err != nil {
			return "", err
		}
		return marshalElasticsearchResult(result)
	case "delete":
		result, err := svc.DeleteIndex(ctx, assetID, strings.TrimSpace(aictx.ArgString(args, "index")))
		if err != nil {
			return "", err
		}
		return marshalElasticsearchResult(result)
	case "refresh":
		index := strings.TrimSpace(aictx.ArgString(args, "index"))
		if index == "" {
			return "", fmt.Errorf("missing required parameter for index refresh: index")
		}
		if err := svc.RefreshIndex(ctx, elasticsearch_svc.IndexActionRequest{
			AssetID: assetID,
			Index:   index,
		}); err != nil {
			return "", err
		}
		return fmt.Sprintf("refreshed index %q", index), nil
	default:
		return "", fmt.Errorf("unsupported elasticsearch command %q", elasticsearchCommandForm("index", operation))
	}
}

func HandleElasticsearchDocument(ctx context.Context, args map[string]any) (string, error) {
	assetID := aictx.ArgInt64(args, "asset_id")
	operation := NormalizeElasticsearchOperation(aictx.ArgString(args, "operation"), "search")
	if assetID == 0 {
		return "", fmt.Errorf("missing required parameter: asset_id")
	}
	svc, release := elasticsearchServiceFromCtx(ctx)
	defer release()

	switch operation {
	case "search":
		req := elasticsearch_svc.SearchDocumentsRequest{
			AssetID: assetID,
			Index:   strings.TrimSpace(aictx.ArgString(args, "index")),
			Query:   aictx.ArgString(args, "query"),
			From:    int(aictx.ArgInt64(args, "from")),
			Size:    int(aictx.ArgInt64(args, "size")),
		}
		result, err := svc.SearchDocuments(ctx, req)
		if err != nil {
			return "", err
		}
		return marshalElasticsearchResult(result)
	case "index":
		req := elasticsearch_svc.IndexDocumentRequest{
			AssetID: assetID,
			Index:   strings.TrimSpace(aictx.ArgString(args, "index")),
			ID:      strings.TrimSpace(aictx.ArgString(args, "id")),
			Doc:     []byte(aictx.ArgString(args, "doc")),
		}
		result, err := svc.IndexDocument(ctx, req)
		if err != nil {
			return "", err
		}
		return marshalElasticsearchResult(result)
	default:
		return "", fmt.Errorf("unsupported elasticsearch command %q", elasticsearchCommandForm("document", operation))
	}
}

func HandleElasticsearchAlias(ctx context.Context, args map[string]any) (string, error) {
	assetID := aictx.ArgInt64(args, "asset_id")
	operation := NormalizeElasticsearchOperation(aictx.ArgString(args, "operation"), "list")
	if assetID == 0 {
		return "", fmt.Errorf("missing required parameter: asset_id")
	}
	svc, release := elasticsearchServiceFromCtx(ctx)
	defer release()

	switch operation {
	case "list":
		result, err := svc.ListAliases(ctx, assetID)
		if err != nil {
			return "", err
		}
		return marshalElasticsearchResult(result)
	case "delete":
		index := strings.TrimSpace(aictx.ArgString(args, "index"))
		name := strings.TrimSpace(aictx.ArgString(args, "name"))
		if index == "" {
			return "", fmt.Errorf("missing required parameter for alias delete: index")
		}
		if name == "" {
			return "", fmt.Errorf("missing required parameter for alias delete: --name")
		}
		if err := svc.DeleteAlias(ctx, elasticsearch_svc.DeleteAliasRequest{
			AssetID: assetID,
			Index:   index,
			Name:    name,
		}); err != nil {
			return "", err
		}
		return fmt.Sprintf("deleted alias %q from index %q", name, index), nil
	default:
		return "", fmt.Errorf("unsupported elasticsearch command %q", elasticsearchCommandForm("alias", operation))
	}
}

func HandleElasticsearchSnapshot(ctx context.Context, args map[string]any) (string, error) {
	assetID := aictx.ArgInt64(args, "asset_id")
	operation := NormalizeElasticsearchOperation(aictx.ArgString(args, "operation"), "list")
	if assetID == 0 {
		return "", fmt.Errorf("missing required parameter: asset_id")
	}
	svc, release := elasticsearchServiceFromCtx(ctx)
	defer release()

	switch operation {
	case "list":
		result, err := svc.ListSnapshotRepositories(ctx, assetID)
		if err != nil {
			return "", err
		}
		return marshalElasticsearchResult(result)
	default:
		return "", fmt.Errorf("unsupported elasticsearch command %q", elasticsearchCommandForm("snapshot", operation))
	}
}

func NormalizeElasticsearchOperation(operation, fallback string) string {
	operation = strings.ToLower(strings.TrimSpace(operation))
	if operation == "" {
		return fallback
	}
	return operation
}

func marshalElasticsearchResult(v any) (string, error) {
	return marshalKafkaResult(v)
}

// ElasticsearchCreateIndexRequestFromArgs 把 args map 翻译成 typed CreateIndexRequest,
// 与 elasticsearchFlagsToArgs 写在同一个文件,确保 handler 读 target key 与 parser 写
// target key 一致 — 把"builder"和"reader"集中到一处,锁住它们的协议。
func ElasticsearchCreateIndexRequestFromArgs(assetID int64, args map[string]any) (elasticsearch_svc.CreateIndexRequest, error) {
	index := strings.TrimSpace(aictx.ArgString(args, "index"))
	if index == "" {
		return elasticsearch_svc.CreateIndexRequest{}, fmt.Errorf("missing required parameter for index create: index")
	}
	return elasticsearch_svc.CreateIndexRequest{
		AssetID:  assetID,
		Name:     index,
		Shards:   int(aictx.ArgInt64(args, "shards")),
		Replicas: int(aictx.ArgInt64(args, "replicas")),
	}, nil
}

func elasticsearchCommandForm(family, operation string) string {
	return family + " " + operation
}