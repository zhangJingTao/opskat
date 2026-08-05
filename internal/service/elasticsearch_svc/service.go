package elasticsearch_svc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	elastic "github.com/elastic/go-elasticsearch/v7"
	"github.com/elastic/go-elasticsearch/v7/esapi"
	"github.com/cago-frame/cago/pkg/logger"
	"go.uber.org/zap"

	"github.com/opskat/opskat/internal/connpool"
	"github.com/opskat/opskat/internal/model/entity/asset_entity"
	"github.com/opskat/opskat/internal/service/asset_svc"
	"github.com/opskat/opskat/internal/service/credential_mgr_svc"
	"github.com/opskat/opskat/internal/service/credential_resolver"
	"github.com/opskat/opskat/internal/sshpool"
)

const (
	defaultESOperationTimeout = 30 * time.Second
	defaultESTestTimeout      = 10 * time.Second
)

type Service struct {
	sshPool *sshpool.Pool
	clients *connpool.ElasticsearchClientManager
}

func New(sshPool *sshpool.Pool) *Service {
	return &Service{
		sshPool: sshPool,
		clients: connpool.NewElasticsearchClientManager(sshPool),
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

func (s *Service) TestConnection(ctx context.Context, cfg *asset_entity.ElasticsearchConfig, plainPassword string, tunnelID int64) error {
	if cfg == nil {
		return fmt.Errorf("elasticsearch 配置为空")
	}
	password, err := s.resolvePassword(ctx, cfg, plainPassword)
	if err != nil {
		return fmt.Errorf("解析 Elasticsearch 凭据失败: %w", err)
	}
	cfg.Proxy = credential_resolver.Default().DecryptProxyPassword(cfg.Proxy)
	testAsset := &asset_entity.Asset{Type: asset_entity.AssetTypeElasticsearch, SSHTunnelID: tunnelID}
	_, closeIdle, err := connpool.DialElasticsearch(ctx, testAsset, cfg, password, s.sshPool)
	if err != nil {
		return err
	}
	// 测试连接不进池,连接用完立刻释放,避免每点一次"测试"就留一条 keep-alive。
	closeIdle()
	return nil
}

// resolvePassword 根据 auth_type 决定走何种解析(APIKey 走独立 ID / 内联字段,其他走 PasswordSource)。
func (s *Service) resolvePassword(ctx context.Context, cfg *asset_entity.ElasticsearchConfig, plain string) (string, error) {
	if plain != "" {
		return plain, nil
	}
	auth := strings.ToLower(strings.TrimSpace(cfg.AuthType))
	if auth == "" {
		auth = asset_entity.ElasticAuthNone
	}
	switch auth {
	case asset_entity.ElasticAuthAPIKey:
		if cfg.APIKeyCredentialID > 0 {
			return credential_mgr_svc.GetDecryptedPassword(ctx, cfg.APIKeyCredentialID)
		}
		if cfg.APIKey == "" {
			return "", nil
		}
		dec, err := credential_resolver.Default().ResolvePasswordGeneric(ctx, &passwordSourceShim{credID: cfg.CredentialID, password: cfg.APIKey, viaAPIKey: true})
		if err != nil {
			return cfg.APIKey, nil
		}
		_ = dec
		return dec, nil
	default:
		return credential_resolver.Default().ResolvePasswordGeneric(ctx, cfg)
	}
}

// passwordSourceShim 把 APIKey 当作 password 走 ResolvePasswordGeneric 流程(支持加密内联回退)。
type passwordSourceShim struct {
	credID    int64
	password  string
	viaAPIKey bool
}

func (p *passwordSourceShim) GetCredentialID() int64 { return p.credID }
func (p *passwordSourceShim) GetPassword() string    { return p.password }

func (s *Service) withClient(ctx context.Context, assetID int64, plainPassword string, fn func(context.Context, *elastic.Client, *asset_entity.Asset, *asset_entity.ElasticsearchConfig) error) error {
	asset, cfg, password, err := s.lookup(ctx, assetID, plainPassword)
	if err != nil {
		return err
	}
	opCtx, cancel := context.WithTimeout(ctx, elasticsearchTimeout(cfg, defaultESOperationTimeout))
	defer cancel()
	c, release, err := s.clients.Acquire(opCtx, asset, cfg, password)
	if err != nil {
		return fmt.Errorf("连接 Elasticsearch 失败: %w", err)
	}
	defer release()
	return fn(opCtx, c, asset, cfg)
}

func (s *Service) lookup(ctx context.Context, assetID int64, plainPassword string) (*asset_entity.Asset, *asset_entity.ElasticsearchConfig, string, error) {
	asset, err := asset_svc.Asset().Get(ctx, assetID)
	if err != nil {
		return nil, nil, "", fmt.Errorf("资产不存在: %w", err)
	}
	if !asset.IsElasticsearch() {
		return nil, nil, "", fmt.Errorf("资产不是 Elasticsearch 类型")
	}
	cfg, err := asset.GetElasticsearchConfig()
	if err != nil {
		return nil, nil, "", fmt.Errorf("获取 Elasticsearch 配置失败: %w", err)
	}
	password, err := s.resolvePassword(ctx, cfg, plainPassword)
	if err != nil {
		return nil, nil, "", fmt.Errorf("解析 Elasticsearch 凭据失败: %w", err)
	}
	cfg.Proxy = credential_resolver.Default().DecryptProxyPassword(cfg.Proxy)
	return asset, cfg, password, nil
}

func elasticsearchTimeout(cfg *asset_entity.ElasticsearchConfig, fallback time.Duration) time.Duration {
	if cfg != nil && cfg.RequestTimeoutSeconds > 0 {
		return time.Duration(cfg.RequestTimeoutSeconds) * time.Second
	}
	return fallback
}

// esInternalError 判断是否 ES 内部的 IsError 响应,需要读取 body 才知道具体错误。
type esAPIError struct {
	status int
	body   string
}

func (e *esAPIError) Error() string {
	return fmt.Sprintf("elasticsearch 返回 %d: %s", e.status, e.body)
}

func parseESError(prefix string, resp *esapi.Response) error {
	if resp == nil || !resp.IsError() {
		return nil
	}
	body, _ := io.ReadAll(resp.Body)
	return fmt.Errorf("%s: status=%d, body=%s", prefix, resp.StatusCode, strings.TrimSpace(string(body)))
}

func readJSON(resp *esapi.Response, v any) error {
	defer resp.Body.Close()
	if resp.IsError() {
		body, _ := io.ReadAll(resp.Body)
		return &esAPIError{status: resp.StatusCode, body: strings.TrimSpace(string(body))}
	}
	if v == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

// dumpBody 返回响应 body 的 JSON 字节,用于透传给前端 (search/hits) 不做结构化解析。
func dumpBody(resp *esapi.Response) (json.RawMessage, error) {
	defer resp.Body.Close()
	if resp.IsError() {
		body, _ := io.ReadAll(resp.Body)
		return nil, errors.New(strings.TrimSpace(string(body)))
	}
	buf := &bytes.Buffer{}
	_, err := io.Copy(buf, resp.Body)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(buf.Bytes()), nil
}

// 防止 "imported and not used" 警告被 lint 拦截
var (
	_ = logger.Ctx
	_ = zap.Int64
)
