package rocketmq_svc

import (
	"context"
	"fmt"
	"time"

	"github.com/apache/rocketmq-client-go/v2/admin"
	"github.com/cago-frame/cago/pkg/logger"
	"go.uber.org/zap"

	"github.com/opskat/opskat/internal/connpool"
	"github.com/opskat/opskat/internal/model/entity/asset_entity"
	"github.com/opskat/opskat/internal/service/asset_svc"
	"github.com/opskat/opskat/internal/service/credential_resolver"
	"github.com/opskat/opskat/internal/sshpool"
)

const (
	defaultRocketMQOperationTimeout = 30 * time.Second
	defaultRocketMQTestTimeout      = 10 * time.Second
)

type Service struct {
	sshPool *sshpool.Pool
	clients *connpool.RocketMQClientManager
}

func New(sshPool *sshpool.Pool) *Service {
	return &Service{
		sshPool: sshPool,
		clients: connpool.NewRocketMQClientManager(sshPool),
	}
}

func (s *Service) Close() {
	if s == nil || s.clients == nil {
		return
	}
	s.clients.Close()
}

func (s *Service) CloseAsset(assetID int64) {
	if s == nil || s.clients == nil {
		return
	}
	s.clients.CloseAsset(assetID)
}

func (s *Service) TestConnection(ctx context.Context, cfg *asset_entity.RocketMQConfig, plainPassword string, tunnelID int64) error {
	if cfg == nil {
		return fmt.Errorf("rocketmq 配置为空")
	}
	password := plainPassword
	if password == "" {
		var err error
		password, err = credential_resolver.Default().ResolvePasswordGeneric(ctx, cfg)
		if err != nil {
			return fmt.Errorf("解析 RocketMQ 凭据失败: %w", err)
		}
	}
	cfg.Proxy = credential_resolver.Default().DecryptProxyPassword(cfg.Proxy)
	testAsset := &asset_entity.Asset{Type: asset_entity.AssetTypeRocketMQ, SSHTunnelID: tunnelID}
	a, err := connpool.DialRocketMQAdmin(ctx, testAsset, cfg, password, s.sshPool)
	if err != nil {
		return err
	}
	if cerr := a.Close(); cerr != nil {
		logger.Ctx(ctx).Warn("close rocketmq admin after test", zap.Error(cerr))
	}
	return nil
}

func (s *Service) withAdmin(ctx context.Context, assetID int64, fn func(context.Context, admin.Admin, *asset_entity.Asset, *asset_entity.RocketMQConfig) error) error {
	asset, cfg, password, err := s.lookup(ctx, assetID)
	if err != nil {
		return err
	}
	opCtx, cancel := context.WithTimeout(ctx, rocketMQTimeout(cfg, defaultRocketMQOperationTimeout))
	defer cancel()
	a, release, err := s.clients.AcquireAdmin(opCtx, asset, cfg, password)
	if err != nil {
		return fmt.Errorf("连接 RocketMQ 失败: %w", err)
	}
	defer release()
	return fn(opCtx, a, asset, cfg)
}

func (s *Service) lookup(ctx context.Context, assetID int64) (*asset_entity.Asset, *asset_entity.RocketMQConfig, string, error) {
	asset, err := asset_svc.Asset().Get(ctx, assetID)
	if err != nil {
		return nil, nil, "", fmt.Errorf("资产不存在: %w", err)
	}
	if !asset.IsRocketMQ() {
		return nil, nil, "", fmt.Errorf("资产不是 RocketMQ 类型")
	}
	cfg, err := asset.GetRocketMQConfig()
	if err != nil {
		return nil, nil, "", fmt.Errorf("获取 RocketMQ 配置失败: %w", err)
	}
	password, err := credential_resolver.Default().ResolvePasswordGeneric(ctx, cfg)
	if err != nil {
		return nil, nil, "", fmt.Errorf("解析 RocketMQ 凭据失败: %w", err)
	}
	cfg.Proxy = credential_resolver.Default().DecryptProxyPassword(cfg.Proxy)
	return asset, cfg, password, nil
}

func rocketMQTimeout(cfg *asset_entity.RocketMQConfig, fallback time.Duration) time.Duration {
	if cfg != nil && cfg.RequestTimeoutSeconds > 0 {
		return time.Duration(cfg.RequestTimeoutSeconds) * time.Second
	}
	return fallback
}
