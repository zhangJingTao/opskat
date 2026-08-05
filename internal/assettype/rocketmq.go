package assettype

import (
	"context"
	"fmt"

	"github.com/opskat/opskat/internal/model/entity/asset_entity"
	"github.com/opskat/opskat/internal/model/entity/policy"
	"github.com/opskat/opskat/internal/service/credential_resolver"
	"github.com/opskat/opskat/internal/service/credential_svc"
)

type rocketmqHandler struct{}

func init() {
	Register(&rocketmqHandler{})
	policy.RegisterAssetKind(asset_entity.AssetTypeRocketMQ, policy.PolicyKindRocketMQ)
	policy.RegisterDefaultPolicy(asset_entity.AssetTypeRocketMQ, func() any { return asset_entity.DefaultRocketMQPolicy() })
}

func (h *rocketmqHandler) Type() string     { return asset_entity.AssetTypeRocketMQ }
func (h *rocketmqHandler) DefaultPort() int { return 9876 }

func (h *rocketmqHandler) SafeView(a *asset_entity.Asset) map[string]any {
	cfg, err := a.GetRocketMQConfig()
	if err != nil || cfg == nil {
		return nil
	}
	return map[string]any{
		"name_servers": cfg.NameServers,
		"namespace":    cfg.Namespace,
		"group_name":   cfg.GroupName,
		"client_id":    cfg.ClientID,
		"acl_enabled":  cfg.AclEnabled,
	}
}

// rocketmqUnsupportedArgs 列出 RocketMQ Go SDK v2.1.2 无法消费的传输字段。
// admin / producer / pull consumer 只暴露 WithNsResolver + WithCredentials,
// 没有 TLS 与代理选项;静默接受这些字段会让用户以为链路已加密/走代理,
// 实际是明文直连。加密与跳板统一走 ssh_asset_id(SSH 隧道)。
var rocketmqUnsupportedArgs = []string{
	"tls", "tls_insecure", "tls_server_name", "tls_ca_file", "tls_cert_file", "tls_key_file",
	"proxy", "proxy_chain",
}

func rejectRocketMQUnsupportedArgs(args map[string]any) error {
	for _, key := range rocketmqUnsupportedArgs {
		if _, ok := args[key]; ok {
			return fmt.Errorf("unsupported parameter %q for rocketmq: RocketMQ SDK provides no TLS/proxy transport, use ssh_asset_id instead", key)
		}
	}
	return nil
}

// ResolvePassword 解析 SecretKey。ACL 关闭时返回空字符串,调用方忽略。
func (h *rocketmqHandler) ResolvePassword(ctx context.Context, a *asset_entity.Asset) (string, error) {
	cfg, err := a.GetRocketMQConfig()
	if err != nil {
		return "", fmt.Errorf("get RocketMQ config failed: %w", err)
	}
	return credential_resolver.Default().ResolvePasswordGeneric(ctx, cfg)
}

func (h *rocketmqHandler) DefaultPolicy() any { return asset_entity.DefaultRocketMQPolicy() }
func (h *rocketmqHandler) PolicyKind() string { return policy.PolicyKindRocketMQ }

func (h *rocketmqHandler) ValidateCreateArgs(args map[string]any) error {
	if err := rejectRocketMQUnsupportedArgs(args); err != nil {
		return err
	}
	if len(ArgStringSlice(args, "name_servers")) == 0 {
		return fmt.Errorf("missing required parameter: name_servers for rocketmq type")
	}
	if acl := ArgBool(args, "acl_enabled"); acl {
		if ArgString(args, "access_key") == "" {
			return fmt.Errorf("missing required parameter: access_key for RocketMQ ACL")
		}
		if ArgString(args, "secret_key") == "" && ArgInt64(args, "credential_id") <= 0 {
			return fmt.Errorf("missing required parameter: secret_key or credential_id for RocketMQ ACL")
		}
	}
	return nil
}

func (h *rocketmqHandler) ApplyCreateArgs(_ context.Context, a *asset_entity.Asset, args map[string]any) error {
	if err := rejectRocketMQUnsupportedArgs(args); err != nil {
		return err
	}
	a.SSHTunnelID = ArgInt64(args, "ssh_asset_id")
	cfg := &asset_entity.RocketMQConfig{
		NameServers:           ArgStringSlice(args, "name_servers"),
		Namespace:             ArgString(args, "namespace"),
		GroupName:             ArgString(args, "group_name"),
		ClientID:              ArgString(args, "client_id"),
		AclEnabled:            ArgBool(args, "acl_enabled"),
		AccessKey:             ArgString(args, "access_key"),
		CredentialID:          ArgInt64(args, "credential_id"),
		SecretCredentialID:    ArgInt64(args, "secret_credential_id"),
		RequestTimeoutSeconds: ArgInt(args, "request_timeout_seconds"),
		MessagePreviewBytes:   ArgInt(args, "message_preview_bytes"),
		MessageFetchLimit:     ArgInt(args, "message_fetch_limit"),
		SSHAssetID:            a.SSHTunnelID,
	}
	if secret := ArgString(args, "secret_key"); secret != "" {
		encrypted, err := credential_svc.Default().Encrypt(secret)
		if err != nil {
			return fmt.Errorf("encrypt RocketMQ secret: %w", err)
		}
		cfg.SecretKey = encrypted
		cfg.CredentialID = 0
	}
	return a.SetRocketMQConfig(cfg)
}

func (h *rocketmqHandler) ApplyUpdateArgs(_ context.Context, a *asset_entity.Asset, args map[string]any) error {
	if err := rejectRocketMQUnsupportedArgs(args); err != nil {
		return err
	}
	cfg, err := a.GetRocketMQConfig()
	if err != nil || cfg == nil {
		return err
	}
	if v := ArgStringSlice(args, "name_servers"); len(v) > 0 {
		cfg.NameServers = v
	}
	if _, ok := args["namespace"]; ok {
		cfg.Namespace = ArgString(args, "namespace")
	}
	if _, ok := args["group_name"]; ok {
		cfg.GroupName = ArgString(args, "group_name")
	}
	if _, ok := args["client_id"]; ok {
		cfg.ClientID = ArgString(args, "client_id")
	}
	if _, ok := args["acl_enabled"]; ok {
		cfg.AclEnabled = ArgBool(args, "acl_enabled")
	}
	if _, ok := args["access_key"]; ok {
		cfg.AccessKey = ArgString(args, "access_key")
	}
	if _, ok := args["credential_id"]; ok {
		cfg.CredentialID = ArgInt64(args, "credential_id")
	}
	if _, ok := args["secret_credential_id"]; ok {
		cfg.SecretCredentialID = ArgInt64(args, "secret_credential_id")
	}
	if _, ok := args["request_timeout_seconds"]; ok {
		cfg.RequestTimeoutSeconds = ArgInt(args, "request_timeout_seconds")
	}
	if _, ok := args["message_preview_bytes"]; ok {
		cfg.MessagePreviewBytes = ArgInt(args, "message_preview_bytes")
	}
	if _, ok := args["message_fetch_limit"]; ok {
		cfg.MessageFetchLimit = ArgInt(args, "message_fetch_limit")
	}
	if _, ok := args["ssh_asset_id"]; ok {
		a.SSHTunnelID = ArgInt64(args, "ssh_asset_id")
		cfg.SSHAssetID = a.SSHTunnelID
	}
	if secret := ArgString(args, "secret_key"); secret != "" {
		encrypted, err := credential_svc.Default().Encrypt(secret)
		if err != nil {
			return fmt.Errorf("encrypt RocketMQ secret: %w", err)
		}
		cfg.SecretKey = encrypted
		cfg.CredentialID = 0
	}
	return a.SetRocketMQConfig(cfg)
}
