// Package elasticsearch 实现 Elasticsearch binder：集群、索引、文档管理。
package elasticsearch

import (
	"context"

	"github.com/opskat/opskat/internal/assetconn"
	"github.com/opskat/opskat/internal/model/entity/asset_entity"
	"github.com/opskat/opskat/internal/service/conntest"
	"github.com/opskat/opskat/internal/service/elasticsearch_svc"
	"github.com/opskat/opskat/internal/sshpool"
)

// LangProvider 由 system binder 实现。
type LangProvider interface {
	Lang() string
}

// Elasticsearch binder。
type Elasticsearch struct {
	appCtx  context.Context
	ctx     context.Context
	lang    LangProvider
	pool    *sshpool.Pool
	service *elasticsearch_svc.Service
}

// New 构造 Elasticsearch binder。
func New(appCtx context.Context, lang LangProvider, pool *sshpool.Pool) *Elasticsearch {
	e := &Elasticsearch{
		appCtx:  appCtx,
		lang:    lang,
		pool:    pool,
		service: elasticsearch_svc.New(pool),
	}
	conntest.Register(asset_entity.AssetTypeElasticsearch, e.testConnection)
	assetconn.RegisterInvalidator("elasticsearch", func(_ context.Context, assetID int64) error {
		e.service.CloseAsset(assetID)
		return nil
	})
	return e
}

// Service 返回底层服务,供 ai binder 在 chat ctx 中注入。
func (e *Elasticsearch) Service() *elasticsearch_svc.Service { return e.service }

// Startup 保存 Wails ctx。
func (e *Elasticsearch) Startup(ctx context.Context) { e.ctx = ctx }

// Cleanup 关闭 Elasticsearch 客户端连接池。
func (e *Elasticsearch) Cleanup() {
	if e.service != nil {
		e.service.Close()
		e.service = nil
	}
}
