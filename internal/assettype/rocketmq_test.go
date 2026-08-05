package assettype

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/opskat/opskat/internal/model/entity/asset_entity"
)

func TestRocketMQHandler_SafeViewNoSecrets(t *testing.T) {
	h := &rocketmqHandler{}
	a := &asset_entity.Asset{Type: asset_entity.AssetTypeRocketMQ}
	require.NoError(t, a.SetRocketMQConfig(&asset_entity.RocketMQConfig{
		NameServers:        []string{"10.0.0.1:9876", "10.0.0.2:9876"},
		Namespace:          "MQ_INST_xxx",
		GroupName:          "opskat",
		ClientID:           "opskat-rocketmq",
		AclEnabled:         true,
		AccessKey:          "AKID-must-not-leak",
		CredentialID:       42,
		SecretCredentialID: 43,
		SecretKey:          "encrypted-blob-must-not-leak",
		TLS:                true,
		TLSKeyFile:         "/path/to/key.pem",
		TLSCertFile:        "/path/to/cert.pem",
		TLSCAFile:          "/path/to/ca.pem",
		TLSServerName:      "rmq.example.com",
	}))
	view := h.SafeView(a)
	require.NotNil(t, view)

	// 公共字段应当透出,以便 UI 能展示连接信息。
	assert.Contains(t, view, "name_servers")
	assert.Contains(t, view, "namespace")
	assert.Contains(t, view, "group_name")
	assert.Contains(t, view, "client_id")
	assert.Contains(t, view, "acl_enabled")
	assert.Equal(t, []string{"10.0.0.1:9876", "10.0.0.2:9876"}, view["name_servers"])
	assert.Equal(t, true, view["acl_enabled"])

	// tls 必须不出现:RocketMQ SDK v2.1.2 没有 TLS 传输选项,展示这个开关会让
	// 用户以为链路已加密,实际是明文直连。
	assert.NotContains(t, view, "tls")
	assert.NotContains(t, view, "tls_insecure")
	assert.NotContains(t, view, "tls_server_name")
	assert.NotContains(t, view, "proxy")
	assert.NotContains(t, view, "proxy_chain")

	// 任何身份/凭据/密钥相关信息必须不出现在 SafeView——按
	// kafka.SafeView 的同形契约。access_key 本身虽是标识,但与 secret_key
	// 配对使用即可认证,故与 username/secret_key/credential_id 同等敏感。
	assert.NotContains(t, view, "access_key")
	assert.NotContains(t, view, "secret_key")
	assert.NotContains(t, view, "credential_id")
	assert.NotContains(t, view, "secret_credential_id")
	assert.NotContains(t, view, "api_key")
	assert.NotContains(t, view, "password")
	assert.NotContains(t, view, "tls_key_file")
	assert.NotContains(t, view, "tls_cert_file")
}

func TestRocketMQHandler_SafeViewNilConfig(t *testing.T) {
	h := &rocketmqHandler{}
	view := h.SafeView(&asset_entity.Asset{Type: asset_entity.AssetTypeRocketMQ})
	assert.Nil(t, view, "无 config 时 SafeView 必须返回 nil,不暴露默认字段")
}

func TestRocketMQHandler_ValidateCreateArgsRequiresNameServers(t *testing.T) {
	h := &rocketmqHandler{}
	assert.Error(t, h.ValidateCreateArgs(map[string]any{}), "missing name_servers should fail")
	assert.NoError(t, h.ValidateCreateArgs(map[string]any{
		"name_servers": []any{"10.0.0.1:9876"},
	}))
}

func TestRocketMQHandler_ValidateCreateArgsACLRequiresCredentials(t *testing.T) {
	h := &rocketmqHandler{}
	base := map[string]any{
		"name_servers": []any{"10.0.0.1:9876"},
		"acl_enabled":  true,
	}
	assert.Error(t, h.ValidateCreateArgs(base), "acl_enabled without access_key should fail")
	base["access_key"] = "AKID-test"
	assert.Error(t, h.ValidateCreateArgs(base), "acl_enabled with access_key but no secret should fail")
	base["secret_key"] = "sk-test"
	assert.NoError(t, h.ValidateCreateArgs(base), "acl_enabled with access_key+secret_key should pass")
	delete(base, "secret_key")
	base["credential_id"] = float64(42)
	assert.NoError(t, h.ValidateCreateArgs(base), "acl_enabled with credential_id should pass")
}

func TestRocketMQHandler_ApplyCreateArgsEncryptsSecret(t *testing.T) {
	h := &rocketmqHandler{}
	a := &asset_entity.Asset{Type: asset_entity.AssetTypeRocketMQ}
	err := h.ApplyCreateArgs(context.Background(), a, map[string]any{
		"name_servers": []any{"10.0.0.1:9876"},
		"acl_enabled":  true,
		"access_key":   "AKID-test",
		"secret_key":   "sk-plaintext",
	})
	require.NoError(t, err)
	cfg, err := a.GetRocketMQConfig()
	require.NoError(t, err)
	assert.Equal(t, "AKID-test", cfg.AccessKey)
	assert.NotEmpty(t, cfg.SecretKey)
	assert.NotEqual(t, "sk-plaintext", cfg.SecretKey, "secret_key 必须以密文形式落库")
	assert.Equal(t, int64(0), cfg.CredentialID, "inline secret_key 优先于 credential_id")
}

func TestRocketMQHandler_ApplyCreateArgsManagedCredential(t *testing.T) {
	h := &rocketmqHandler{}
	a := &asset_entity.Asset{Type: asset_entity.AssetTypeRocketMQ}
	err := h.ApplyCreateArgs(context.Background(), a, map[string]any{
		"name_servers":  []any{"10.0.0.1:9876"},
		"acl_enabled":   true,
		"access_key":    "AKID-test",
		"credential_id": float64(42),
	})
	require.NoError(t, err)
	cfg, err := a.GetRocketMQConfig()
	require.NoError(t, err)
	assert.Equal(t, int64(42), cfg.CredentialID, "managed credential 应写入 CredentialID")
	assert.Empty(t, cfg.SecretKey, "managed credential 模式下不应同时存 secret_key")
}

func TestRocketMQHandler_ApplyUpdateArgsSwitchesCredentialSource(t *testing.T) {
	h := &rocketmqHandler{}
	a := &asset_entity.Asset{Type: asset_entity.AssetTypeRocketMQ}
	require.NoError(t, a.SetRocketMQConfig(&asset_entity.RocketMQConfig{
		NameServers:  []string{"10.0.0.1:9876"},
		AclEnabled:   true,
		AccessKey:    "AKID-test",
		CredentialID: 7,
	}))
	// 切换到 managed credential:7 -> 42。
	require.NoError(t, h.ApplyUpdateArgs(context.Background(), a, map[string]any{
		"credential_id": float64(42),
	}))
	cfg, err := a.GetRocketMQConfig()
	require.NoError(t, err)
	assert.Equal(t, int64(42), cfg.CredentialID, "credential_id 更新应替换原值")
	// 切换到 inline secret_key 时必须清空旧 credential_id 并落密文。
	require.NoError(t, h.ApplyUpdateArgs(context.Background(), a, map[string]any{
		"secret_key": "new-plain",
	}))
	cfg, err = a.GetRocketMQConfig()
	require.NoError(t, err)
	assert.Equal(t, int64(0), cfg.CredentialID, "inline secret_key 必须清空 credential_id")
	assert.NotEmpty(t, cfg.SecretKey)
	assert.NotEqual(t, "new-plain", cfg.SecretKey)
}

func TestRocketMQHandler_ApplyUpdateArgsPreservesOmittedFields(t *testing.T) {
	h := &rocketmqHandler{}
	a := &asset_entity.Asset{Type: asset_entity.AssetTypeRocketMQ}
	require.NoError(t, a.SetRocketMQConfig(&asset_entity.RocketMQConfig{
		NameServers: []string{"old:9876"},
		Namespace:   "MQ_OLD",
		GroupName:   "opskat",
		ClientID:    "opskat-rocketmq",
	}))
	// 不传 namespace: 必须保留原值。
	require.NoError(t, h.ApplyUpdateArgs(context.Background(), a, map[string]any{
		"name_servers": []any{"new:9876"},
	}))
	cfg, err := a.GetRocketMQConfig()
	require.NoError(t, err)
	assert.Equal(t, []string{"new:9876"}, cfg.NameServers, "name_servers 应被更新")
	assert.Equal(t, "MQ_OLD", cfg.Namespace, "未传的 namespace 必须保留")
	assert.Equal(t, "opskat", cfg.GroupName)
}

// RocketMQ SDK v2.1.2 admin / producer / pull consumer 只有 WithNsResolver +
// WithCredentials,没有 TLS/代理选项。静默接受这些字段会让资产看起来"已加密",
// 实际明文直连——所以三个入口(校验/创建/更新)都必须 fail-closed。
func TestRocketMQHandler_RejectsUnsupportedTransportArgs(t *testing.T) {
	h := &rocketmqHandler{}
	for _, key := range []string{
		"tls", "tls_insecure", "tls_server_name", "tls_ca_file", "tls_cert_file", "tls_key_file",
		"proxy", "proxy_chain",
	} {
		t.Run(key, func(t *testing.T) {
			args := map[string]any{"name_servers": []any{"10.0.0.1:9876"}, key: true}

			assert.ErrorContains(t, h.ValidateCreateArgs(args), key,
				"ValidateCreateArgs 必须拒绝 SDK 无法消费的传输字段")

			a := &asset_entity.Asset{Type: asset_entity.AssetTypeRocketMQ}
			assert.ErrorContains(t, h.ApplyCreateArgs(context.Background(), a, args), key)
			assert.Empty(t, a.Config, "被拒绝的创建不得写入任何 config")

			b := &asset_entity.Asset{Type: asset_entity.AssetTypeRocketMQ}
			require.NoError(t, b.SetRocketMQConfig(&asset_entity.RocketMQConfig{
				NameServers: []string{"10.0.0.1:9876"},
			}))
			before := b.Config
			assert.ErrorContains(t, h.ApplyUpdateArgs(context.Background(), b, args), key)
			assert.Equal(t, before, b.Config, "被拒绝的更新不得改动 config")
		})
	}
}

// ssh_asset_id 是 RocketMQ 唯一受支持的传输加固手段,必须仍然可用。
func TestRocketMQHandler_ApplyCreateArgsAcceptsSSHTunnel(t *testing.T) {
	h := &rocketmqHandler{}
	a := &asset_entity.Asset{Type: asset_entity.AssetTypeRocketMQ}
	require.NoError(t, h.ApplyCreateArgs(context.Background(), a, map[string]any{
		"name_servers": []any{"10.0.0.1:9876"},
		"ssh_asset_id": float64(9),
	}))
	cfg, err := a.GetRocketMQConfig()
	require.NoError(t, err)
	assert.Equal(t, int64(9), a.SSHTunnelID)
	assert.Equal(t, int64(9), cfg.SSHAssetID)
}

func TestRocketMQHandler_DefaultPolicy(t *testing.T) {
	h := &rocketmqHandler{}
	p := h.DefaultPolicy()
	require.NotNil(t, p)
}
