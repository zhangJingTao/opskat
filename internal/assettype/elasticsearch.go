package assettype

import (
	"context"
	"fmt"
	"strings"

	"github.com/opskat/opskat/internal/model/entity/asset_entity"
	"github.com/opskat/opskat/internal/model/entity/policy"
	"github.com/opskat/opskat/internal/service/credential_mgr_svc"
	"github.com/opskat/opskat/internal/service/credential_resolver"
	"github.com/opskat/opskat/internal/service/credential_svc"
)

type elasticsearchHandler struct{}

func init() {
	Register(&elasticsearchHandler{})
	policy.RegisterAssetKind(asset_entity.AssetTypeElasticsearch, policy.PolicyKindElasticsearch)
	policy.RegisterDefaultPolicy(asset_entity.AssetTypeElasticsearch, func() any { return asset_entity.DefaultElasticsearchPolicy() })
}

func (h *elasticsearchHandler) Type() string     { return asset_entity.AssetTypeElasticsearch }
func (h *elasticsearchHandler) DefaultPort() int { return 9200 }

// normalizeElasticsearchAuthType 把用户输入的 auth_type 规范化为常量值
// (none / basic / apikey)。ResolvePassword 与 Apply*Args 都依赖这个规范值做
// 分支判断,未规范化的输入会导致 APIKey 被当作 basic 处理(api_key 字段永不读取)
// 或 credential_id 与 api_key_credential_id 相互串味。
func normalizeElasticsearchAuthType(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "", asset_entity.ElasticAuthNone:
		return asset_entity.ElasticAuthNone, nil
	case "basic", "basic_auth", "username":
		return asset_entity.ElasticAuthBasic, nil
	case "api_key", "apikey", "api-key":
		return asset_entity.ElasticAuthAPIKey, nil
	default:
		return "", fmt.Errorf("unsupported Elasticsearch auth_type: %s", raw)
	}
}

func (h *elasticsearchHandler) SafeView(a *asset_entity.Asset) map[string]any {
	cfg, err := a.GetElasticsearchConfig()
	if err != nil || cfg == nil {
		return nil
	}
	return map[string]any{
		"urls":      cfg.URLs,
		"auth_type": cfg.AuthType,
		"username":  cfg.Username,
		"tls":       cfg.TLS || anyHTTPSURL(cfg.URLs),
	}
}

// anyHTTPSURL 即使 cfg.TLS 未勾选,只要 URL 是 https:// 就当作 TLS 已启用。
func anyHTTPSURL(urls []string) bool {
	for _, u := range urls {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(u)), "https://") {
			return true
		}
	}
	return false
}

// ResolvePassword 解析 Password/Basic 与 APIKey(由 auth_type 决定),非匹配模式返回空。
func (h *elasticsearchHandler) ResolvePassword(ctx context.Context, a *asset_entity.Asset) (string, error) {
	cfg, err := a.GetElasticsearchConfig()
	if err != nil {
		return "", fmt.Errorf("get Elasticsearch config failed: %w", err)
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
		decrypted, err := credential_svc.Default().Decrypt(cfg.APIKey)
		if err != nil {
			return cfg.APIKey, nil // 视为明文(测试连接场景)
		}
		return decrypted, nil
	default:
		return credential_resolver.Default().ResolvePasswordGeneric(ctx, cfg)
	}
}

func (h *elasticsearchHandler) DefaultPolicy() any { return asset_entity.DefaultElasticsearchPolicy() }
func (h *elasticsearchHandler) PolicyKind() string { return policy.PolicyKindElasticsearch }

func (h *elasticsearchHandler) ValidateCreateArgs(args map[string]any) error {
	if len(ArgStringSlice(args, "urls")) == 0 {
		return fmt.Errorf("missing required parameter: urls for elasticsearch type")
	}
	auth, err := normalizeElasticsearchAuthType(ArgString(args, "auth_type"))
	if err != nil {
		return err
	}
	switch auth {
	case "", asset_entity.ElasticAuthNone:
	case asset_entity.ElasticAuthBasic:
		if ArgString(args, "username") == "" {
			return fmt.Errorf("missing required parameter: username for Elasticsearch basic auth")
		}
		if ArgString(args, "password") == "" && ArgInt64(args, "credential_id") <= 0 {
			return fmt.Errorf("missing required parameter: password or credential_id for Elasticsearch basic auth")
		}
	case asset_entity.ElasticAuthAPIKey:
		if ArgString(args, "api_key") == "" && ArgInt64(args, "api_key_credential_id") <= 0 {
			return fmt.Errorf("missing required parameter: api_key or api_key_credential_id for Elasticsearch APIKey auth")
		}
	}
	return nil
}

func (h *elasticsearchHandler) ApplyCreateArgs(_ context.Context, a *asset_entity.Asset, args map[string]any) error {
	a.SSHTunnelID = ArgInt64(args, "ssh_asset_id")
	normalizedAuth, err := normalizeElasticsearchAuthType(ArgString(args, "auth_type"))
	if err != nil {
		return err
	}
	cfg := &asset_entity.ElasticsearchConfig{
		URLs:                  ArgStringSlice(args, "urls"),
		AuthType:              normalizedAuth,
		Username:              ArgString(args, "username"),
		CredentialID:          ArgInt64(args, "credential_id"),
		APIKeyCredentialID:    ArgInt64(args, "api_key_credential_id"),
		TLS:                   ArgBool(args, "tls") || anyHTTPSURL(ArgStringSlice(args, "urls")),
		TLSInsecure:           ArgBool(args, "tls_insecure"),
		TLSServerName:         ArgString(args, "tls_server_name"),
		TLSCAFile:             ArgString(args, "tls_ca_file"),
		TLSCertFile:           ArgString(args, "tls_cert_file"),
		TLSKeyFile:            ArgString(args, "tls_key_file"),
		RequestTimeoutSeconds: ArgInt(args, "request_timeout_seconds"),
		SSHAssetID:            a.SSHTunnelID,
	}
	if password := ArgString(args, "password"); password != "" {
		encrypted, err := credential_svc.Default().Encrypt(password)
		if err != nil {
			return fmt.Errorf("encrypt Elasticsearch password: %w", err)
		}
		cfg.Password = encrypted
		cfg.CredentialID = 0
	}
	if apiKey := ArgString(args, "api_key"); apiKey != "" {
		encrypted, err := credential_svc.Default().Encrypt(apiKey)
		if err != nil {
			return fmt.Errorf("encrypt Elasticsearch API key: %w", err)
		}
		cfg.APIKey = encrypted
		cfg.APIKeyCredentialID = 0
	}
	return a.SetElasticsearchConfig(cfg)
}

func (h *elasticsearchHandler) ApplyUpdateArgs(_ context.Context, a *asset_entity.Asset, args map[string]any) error {
	cfg, err := a.GetElasticsearchConfig()
	if err != nil || cfg == nil {
		return err
	}
	if v := ArgStringSlice(args, "urls"); len(v) > 0 {
		cfg.URLs = v
		cfg.TLS = cfg.TLS || anyHTTPSURL(v)
	}
	authChanged := false
	if _, ok := args["auth_type"]; ok {
		normalizedAuth, err := normalizeElasticsearchAuthType(ArgString(args, "auth_type"))
		if err != nil {
			return err
		}
		if normalizedAuth != cfg.AuthType {
			authChanged = true
		}
		cfg.AuthType = normalizedAuth
	}
	if authChanged {
		// 切换认证模式时清空对端凭据,避免 dead reference。
		switch cfg.AuthType {
		case asset_entity.ElasticAuthBasic:
			cfg.APIKey = ""
			cfg.APIKeyCredentialID = 0
		case asset_entity.ElasticAuthAPIKey:
			cfg.Password = ""
			cfg.CredentialID = 0
			cfg.Username = ""
		case asset_entity.ElasticAuthNone:
			cfg.Password = ""
			cfg.CredentialID = 0
			cfg.APIKey = ""
			cfg.APIKeyCredentialID = 0
			cfg.Username = ""
		}
	}
	if _, ok := args["username"]; ok {
		cfg.Username = ArgString(args, "username")
	}
	if _, ok := args["credential_id"]; ok {
		cfg.CredentialID = ArgInt64(args, "credential_id")
	}
	if _, ok := args["api_key_credential_id"]; ok {
		cfg.APIKeyCredentialID = ArgInt64(args, "api_key_credential_id")
	}
	if _, ok := args["tls"]; ok {
		cfg.TLS = ArgBool(args, "tls") || anyHTTPSURL(cfg.URLs)
	}
	if _, ok := args["tls_insecure"]; ok {
		cfg.TLSInsecure = ArgBool(args, "tls_insecure")
	}
	if _, ok := args["tls_server_name"]; ok {
		cfg.TLSServerName = ArgString(args, "tls_server_name")
	}
	if _, ok := args["tls_ca_file"]; ok {
		cfg.TLSCAFile = ArgString(args, "tls_ca_file")
	}
	if _, ok := args["tls_cert_file"]; ok {
		cfg.TLSCertFile = ArgString(args, "tls_cert_file")
	}
	if _, ok := args["tls_key_file"]; ok {
		cfg.TLSKeyFile = ArgString(args, "tls_key_file")
	}
	if _, ok := args["request_timeout_seconds"]; ok {
		cfg.RequestTimeoutSeconds = ArgInt(args, "request_timeout_seconds")
	}
	if _, ok := args["ssh_asset_id"]; ok {
		a.SSHTunnelID = ArgInt64(args, "ssh_asset_id")
		cfg.SSHAssetID = a.SSHTunnelID
	}
	if password := ArgString(args, "password"); password != "" {
		encrypted, err := credential_svc.Default().Encrypt(password)
		if err != nil {
			return fmt.Errorf("encrypt Elasticsearch password: %w", err)
		}
		cfg.Password = encrypted
		cfg.CredentialID = 0
	}
	if apiKey := ArgString(args, "api_key"); apiKey != "" {
		encrypted, err := credential_svc.Default().Encrypt(apiKey)
		if err != nil {
			return fmt.Errorf("encrypt Elasticsearch API key: %w", err)
		}
		cfg.APIKey = encrypted
		cfg.APIKeyCredentialID = 0
	}
	return a.SetElasticsearchConfig(cfg)
}
