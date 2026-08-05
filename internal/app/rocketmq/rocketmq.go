// Package rocketmq 实现 RocketMQ binder：Topic 管理与消息浏览/发送。
package rocketmq

import (
	"context"

	"github.com/opskat/opskat/internal/assetconn"
	"github.com/opskat/opskat/internal/model/entity/asset_entity"
	"github.com/opskat/opskat/internal/service/conntest"
	"github.com/opskat/opskat/internal/service/rocketmq_svc"
	"github.com/opskat/opskat/internal/sshpool"
)

// LangProvider 由 system binder 实现。
type LangProvider interface {
	Lang() string
}

// RocketMQ binder。
type RocketMQ struct {
	appCtx  context.Context
	ctx     context.Context
	lang    LangProvider
	pool    *sshpool.Pool
	service *rocketmq_svc.Service
}

// New 构造 RocketMQ binder。
func New(appCtx context.Context, lang LangProvider, pool *sshpool.Pool) *RocketMQ {
	r := &RocketMQ{
		appCtx:  appCtx,
		lang:    lang,
		pool:    pool,
		service: rocketmq_svc.New(pool),
	}
	conntest.Register(asset_entity.AssetTypeRocketMQ, r.testConnection)
	assetconn.RegisterInvalidator("rocketmq", func(_ context.Context, assetID int64) error {
		r.service.CloseAsset(assetID)
		return nil
	})
	return r
}

// Service 返回底层服务,供 ai binder 在 chat ctx 中注入。
func (r *RocketMQ) Service() *rocketmq_svc.Service { return r.service }

// Startup 保存 Wails ctx。
func (r *RocketMQ) Startup(ctx context.Context) { r.ctx = ctx }

// Cleanup 关闭 RocketMQ 客户端连接池。
func (r *RocketMQ) Cleanup() {
	if r.service != nil {
		r.service.Close()
		r.service = nil
	}
}
