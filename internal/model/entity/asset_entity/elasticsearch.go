package asset_entity

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/opskat/opskat/internal/model/entity/policy"
	"github.com/opskat/opskat/internal/pkg/jsonfield"
)

// Elasticsearch 认证类型
const (
	ElasticAuthNone   = "none"
	ElasticAuthBasic  = "basic"
	ElasticAuthAPIKey = "apikey"
)

// ElasticsearchConfig Elasticsearch 类型的特定配置
type ElasticsearchConfig struct {
	URLs                 []string `json:"urls"`                                 // 至少 1 个 http(s)://host:port
	AuthType             string   `json:"auth_type,omitempty"`                  // none / basic / apikey
	Username             string   `json:"username,omitempty"`
	Password             string   `json:"password,omitempty"`                   // credential_svc 加密（内联，向后兼容）
	CredentialID         int64    `json:"credential_id,omitempty"`              // 统一凭证 ID（密码）
	APIKey               string   `json:"api_key,omitempty"`                    // 预生成的 API key（落库后由 credential_svc 加密）
	APIKeyCredentialID   int64    `json:"api_key_credential_id,omitempty"`
	TLS                  bool     `json:"tls,omitempty"`                        // 启用 TLS（也允许 https:// URL 自动启用）
	TLSInsecure          bool     `json:"tls_insecure,omitempty"`               // 跳过 TLS 证书校验
	TLSServerName        string   `json:"tls_server_name,omitempty"`
	TLSCAFile            string   `json:"tls_ca_file,omitempty"`
	TLSCertFile          string   `json:"tls_cert_file,omitempty"`
	TLSKeyFile           string   `json:"tls_key_file,omitempty"`
	RequestTimeoutSeconds int     `json:"request_timeout_seconds,omitempty"`
	SSHAssetID           int64    `json:"ssh_asset_id,omitempty"`               // Deprecated: use Asset.SSHTunnelID
	Proxy                *ProxyConfig      `json:"proxy,omitempty"`        // SOCKS5 代理（与 SSH 隧道互斥，隧道优先）
	ProxyChain           *ProxyChainConfig `json:"proxy_chain,omitempty"`
}

// ElasticsearchConfig PasswordSource implementation
func (c *ElasticsearchConfig) GetCredentialID() int64 { return c.CredentialID }
func (c *ElasticsearchConfig) GetPassword() string    { return c.Password }

// IsElasticsearch 判断是否 Elasticsearch 类型
func (a *Asset) IsElasticsearch() bool {
	return a.Type == AssetTypeElasticsearch
}

// GetElasticsearchConfig 解析 Elasticsearch 配置
func (a *Asset) GetElasticsearchConfig() (*ElasticsearchConfig, error) {
	if !a.IsElasticsearch() {
		return nil, errors.New("资产不是 Elasticsearch 类型")
	}
	return jsonfield.Unmarshal[ElasticsearchConfig](a.Config, "Elasticsearch配置")
}

// SetElasticsearchConfig 序列化 Elasticsearch 配置到 Config 字段
func (a *Asset) SetElasticsearchConfig(cfg *ElasticsearchConfig) error {
	s, err := jsonfield.Marshal(cfg, "Elasticsearch配置")
	if err != nil {
		return err
	}
	a.Config = s
	return nil
}

// GetElasticsearchPolicy 解析 Elasticsearch 权限策略
func (a *Asset) GetElasticsearchPolicy() (*policy.ElasticsearchPolicy, error) {
	return jsonfield.UnmarshalOrDefault[policy.ElasticsearchPolicy](a.CmdPolicy, "Elasticsearch权限策略")
}

// SetElasticsearchPolicy 序列化 Elasticsearch 权限策略
func (a *Asset) SetElasticsearchPolicy(p *policy.ElasticsearchPolicy) error {
	s, err := jsonfield.MarshalOrClear(p, func(v *policy.ElasticsearchPolicy) bool {
		return v.IsEmpty()
	}, "Elasticsearch权限策略")
	if err != nil {
		return err
	}
	a.CmdPolicy = s
	return nil
}

// validateElasticsearchURL 校验单个 ES URL
func validateElasticsearchURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("elasticsearch url 不能为空")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("elasticsearch url 解析失败: %s: %w", raw, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("elasticsearch url 必须为 http/https: %s", raw)
	}
	if strings.TrimSpace(u.Host) == "" {
		return fmt.Errorf("elasticsearch url 缺少 host: %s", raw)
	}
	return nil
}

// validateElasticsearch 校验 Elasticsearch 类型特定配置
func (a *Asset) validateElasticsearch() error {
	cfg, err := a.GetElasticsearchConfig()
	if err != nil {
		return fmt.Errorf("elasticsearch配置无效: %w", err)
	}
	if len(cfg.URLs) == 0 {
		return errors.New("elasticsearch url不能为空")
	}
	for _, raw := range cfg.URLs {
		if err := validateElasticsearchURL(raw); err != nil {
			return err
		}
	}
	authType := strings.ToLower(strings.TrimSpace(cfg.AuthType))
	if authType == "" {
		authType = ElasticAuthNone
	}
	switch authType {
	case ElasticAuthNone:
	case ElasticAuthBasic:
		if strings.TrimSpace(cfg.Username) == "" {
			return errors.New("elasticsearch Basic 认证时 username 不能为空")
		}
		if cfg.CredentialID == 0 && strings.TrimSpace(cfg.Password) == "" {
			return errors.New("elasticsearch Basic 认证时 password 或 credential_id 不能为空")
		}
	case ElasticAuthAPIKey:
		if cfg.APIKeyCredentialID == 0 && strings.TrimSpace(cfg.APIKey) == "" {
			return errors.New("elasticsearch APIKey 认证时 api_key 或 api_key_credential_id 不能为空")
		}
	default:
		return fmt.Errorf("不支持的 elasticsearch 认证类型: %s", cfg.AuthType)
	}
	if (cfg.TLSCertFile == "") != (cfg.TLSKeyFile == "") {
		return errors.New("elasticsearch TLS客户端证书和私钥必须同时配置")
	}
	if cfg.RequestTimeoutSeconds < 0 || cfg.RequestTimeoutSeconds > 300 {
		return errors.New("elasticsearch 请求超时时间无效")
	}
	return ValidateProxyChain(EffectiveProxyChain(cfg.ProxyChain, firstNonZero(a.SSHTunnelID, cfg.SSHAssetID), cfg.Proxy))
}

// elasticsearchCanConnect 校验 Elasticsearch 资产可连接状态
func (a *Asset) elasticsearchCanConnect() bool {
	cfg, err := a.GetElasticsearchConfig()
	if err != nil {
		return false
	}
	return len(cfg.URLs) > 0
}
