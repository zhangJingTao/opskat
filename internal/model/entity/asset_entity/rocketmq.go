package asset_entity

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/opskat/opskat/internal/model/entity/policy"
	"github.com/opskat/opskat/internal/pkg/jsonfield"
)

// RocketMQ 认证机制常量
const (
	RocketMQAclNone   = "none"
	RocketMQAclSimple = "simple"
)

// RocketMQConfig RocketMQ 类型的特定配置
type RocketMQConfig struct {
	NameServers           []string `json:"name_servers"`
	Namespace             string   `json:"namespace,omitempty"`           // 命名空间（v5 client 区分 env 用的 topic 前缀）
	GroupName             string   `json:"group_name,omitempty"`          // 默认消费组名
	ClientID              string   `json:"client_id,omitempty"`           // 客户端 ID
	AclEnabled            bool     `json:"acl_enabled,omitempty"`         // 启用 ACL
	AccessKey             string   `json:"access_key,omitempty"`          // ACL 访问 key（落库后由 credential_svc 加密）
	SecretKey             string   `json:"secret_key,omitempty"`          // ACL secret key（落库后由 credential_svc 加密）
	CredentialID          int64    `json:"credential_id,omitempty"`       // 统一凭证 ID（access_key/secret_key 组合）
	SecretCredentialID    int64    `json:"secret_credential_id,omitempty"`
	TLS                   bool     `json:"tls,omitempty"`                 // 启用 TLS
	TLSInsecure           bool     `json:"tls_insecure,omitempty"`        // 跳过 TLS 证书校验
	TLSServerName         string   `json:"tls_server_name,omitempty"`
	TLSCAFile             string   `json:"tls_ca_file,omitempty"`
	TLSCertFile           string   `json:"tls_cert_file,omitempty"`
	TLSKeyFile            string   `json:"tls_key_file,omitempty"`
	RequestTimeoutSeconds int      `json:"request_timeout_seconds,omitempty"`
	MessagePreviewBytes   int      `json:"message_preview_bytes,omitempty"`
	MessageFetchLimit     int      `json:"message_fetch_limit,omitempty"`
	SSHAssetID            int64    `json:"ssh_asset_id,omitempty"` // Deprecated: use Asset.SSHTunnelID
	Proxy                 *ProxyConfig      `json:"proxy,omitempty"`        // SOCKS5 代理（与 SSH 隧道互斥，隧道优先）
	ProxyChain            *ProxyChainConfig `json:"proxy_chain,omitempty"`
}

// RocketMQConfig PasswordSource implementation
func (c *RocketMQConfig) GetCredentialID() int64 { return c.CredentialID }
func (c *RocketMQConfig) GetPassword() string    { return c.SecretKey }

// IsRocketMQ 判断是否 RocketMQ 类型
func (a *Asset) IsRocketMQ() bool {
	return a.Type == AssetTypeRocketMQ
}

// GetRocketMQConfig 解析 RocketMQ 配置
func (a *Asset) GetRocketMQConfig() (*RocketMQConfig, error) {
	if !a.IsRocketMQ() {
		return nil, errors.New("资产不是 RocketMQ 类型")
	}
	return jsonfield.Unmarshal[RocketMQConfig](a.Config, "RocketMQ配置")
}

// SetRocketMQConfig 序列化 RocketMQ 配置到 Config 字段
func (a *Asset) SetRocketMQConfig(cfg *RocketMQConfig) error {
	s, err := jsonfield.Marshal(cfg, "RocketMQ配置")
	if err != nil {
		return err
	}
	a.Config = s
	return nil
}

// GetRocketMQPolicy 解析 RocketMQ 权限策略
func (a *Asset) GetRocketMQPolicy() (*policy.RocketMQPolicy, error) {
	return jsonfield.UnmarshalOrDefault[policy.RocketMQPolicy](a.CmdPolicy, "RocketMQ权限策略")
}

// SetRocketMQPolicy 序列化 RocketMQ 权限策略
func (a *Asset) SetRocketMQPolicy(p *policy.RocketMQPolicy) error {
	s, err := jsonfield.MarshalOrClear(p, func(v *policy.RocketMQPolicy) bool {
		return v.IsEmpty()
	}, "RocketMQ权限策略")
	if err != nil {
		return err
	}
	a.CmdPolicy = s
	return nil
}

// validateRocketMQBroker 校验单个 NameServer 地址
func validateRocketMQBroker(addr string) error {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return errors.New("rocketmq nameserver 不能为空")
	}
	host, portText, err := net.SplitHostPort(addr)
	if err != nil || strings.TrimSpace(host) == "" {
		return fmt.Errorf("rocketmq nameserver必须为host:port格式: %s", addr)
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port <= 0 || port > 65535 {
		return fmt.Errorf("rocketmq nameserver端口无效: %s", addr)
	}
	return nil
}

// validateRocketMQ 校验 RocketMQ 类型特定配置
func (a *Asset) validateRocketMQ() error {
	cfg, err := a.GetRocketMQConfig()
	if err != nil {
		return fmt.Errorf("rocketmq配置无效: %w", err)
	}
	if len(cfg.NameServers) == 0 {
		return errors.New("rocketmq nameserver不能为空")
	}
	for _, ns := range cfg.NameServers {
		if err := validateRocketMQBroker(ns); err != nil {
			return err
		}
	}
	if cfg.AclEnabled {
		if strings.TrimSpace(cfg.AccessKey) == "" {
			return errors.New("rocketmq ACL 启用时 access_key 不能为空")
		}
		if strings.TrimSpace(cfg.SecretKey) == "" && cfg.CredentialID == 0 && cfg.SecretCredentialID == 0 {
			return errors.New("rocketmq ACL 启用时 secret_key 或 credential_id 不能为空")
		}
	}
	if (cfg.TLSCertFile == "") != (cfg.TLSKeyFile == "") {
		return errors.New("rocketmq TLS客户端证书和私钥必须同时配置")
	}
	if cfg.RequestTimeoutSeconds < 0 || cfg.RequestTimeoutSeconds > 300 {
		return errors.New("rocketmq 请求超时时间无效")
	}
	if cfg.MessagePreviewBytes < 0 || cfg.MessagePreviewBytes > 1024*1024 {
		return errors.New("rocketmq 消息预览大小无效")
	}
	if cfg.MessageFetchLimit < 0 || cfg.MessageFetchLimit > 1000 {
		return errors.New("rocketmq 消息读取数量无效")
	}
	return ValidateProxyChain(EffectiveProxyChain(cfg.ProxyChain, firstNonZero(a.SSHTunnelID, cfg.SSHAssetID), cfg.Proxy))
}

// rocketMQCanConnect 校验 RocketMQ 资产可连接状态
func (a *Asset) rocketMQCanConnect() bool {
	cfg, err := a.GetRocketMQConfig()
	if err != nil {
		return false
	}
	return len(cfg.NameServers) > 0
}
