package assettype

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/opskat/opskat/internal/model/entity/asset_entity"
)

func TestElasticsearchHandler_SafeViewNoSecrets(t *testing.T) {
	h := &elasticsearchHandler{}
	a := &asset_entity.Asset{Type: asset_entity.AssetTypeElasticsearch}
	require.NoError(t, a.SetElasticsearchConfig(&asset_entity.ElasticsearchConfig{
		URLs:               []string{"https://es.example.com:9200"},
		AuthType:           asset_entity.ElasticAuthBasic,
		Username:           "elastic",
		Password:           "encrypted-blob-must-not-leak",
		APIKey:             "encrypted-apikey-must-not-leak",
		APIKeyCredentialID: 99,
		CredentialID:       7,
		TLS:                true,
		TLSInsecure:        true,
		TLSServerName:      "es.example.com",
		TLSKeyFile:         "/key.pem",
		TLSCertFile:        "/cert.pem",
	}))
	view := h.SafeView(a)
	require.NotNil(t, view)

	// 公共字段应当透出。
	assert.Contains(t, view, "urls")
	assert.Contains(t, view, "auth_type")
	assert.Contains(t, view, "username")
	assert.Contains(t, view, "tls")
	assert.Equal(t, []string{"https://es.example.com:9200"}, view["urls"])
	assert.Equal(t, asset_entity.ElasticAuthBasic, view["auth_type"])
	assert.Equal(t, true, view["tls"])

	// 凭据/密钥绝对不能出现。
	assert.NotContains(t, view, "password")
	assert.NotContains(t, view, "api_key")
	assert.NotContains(t, view, "credential_id")
	assert.NotContains(t, view, "api_key_credential_id")
	assert.NotContains(t, view, "tls_key_file")
	assert.NotContains(t, view, "tls_cert_file")
	assert.NotContains(t, view, "tls_ca_file")
}

func TestElasticsearchHandler_SafeViewNilConfig(t *testing.T) {
	h := &elasticsearchHandler{}
	view := h.SafeView(&asset_entity.Asset{Type: asset_entity.AssetTypeElasticsearch})
	assert.Nil(t, view)
}

func TestElasticsearchHandler_SafeViewHTTPSURLImpliesTLS(t *testing.T) {
	h := &elasticsearchHandler{}
	a := &asset_entity.Asset{Type: asset_entity.AssetTypeElasticsearch}
	require.NoError(t, a.SetElasticsearchConfig(&asset_entity.ElasticsearchConfig{
		URLs: []string{"https://es.example.com:9200"},
	}))
	view := h.SafeView(a)
	require.NotNil(t, view)
	assert.Equal(t, true, view["tls"], "https URL 必须将 tls 标记为 true")
}

func TestElasticsearchHandler_ValidateCreateArgs(t *testing.T) {
	h := &elasticsearchHandler{}
	t.Run("missing urls", func(t *testing.T) {
		assert.Error(t, h.ValidateCreateArgs(map[string]any{}))
	})
	t.Run("urls ok", func(t *testing.T) {
		assert.NoError(t, h.ValidateCreateArgs(map[string]any{
			"urls": []any{"http://es:9200"},
		}))
	})
	t.Run("basic auth needs username+password", func(t *testing.T) {
		assert.Error(t, h.ValidateCreateArgs(map[string]any{
			"urls":      []any{"http://es:9200"},
			"auth_type": "basic",
		}), "basic without username should fail")
		assert.Error(t, h.ValidateCreateArgs(map[string]any{
			"urls":      []any{"http://es:9200"},
			"auth_type": "basic",
			"username":  "elastic",
		}), "basic with username but no password should fail")
		assert.NoError(t, h.ValidateCreateArgs(map[string]any{
			"urls":      []any{"http://es:9200"},
			"auth_type": "basic",
			"username":  "elastic",
			"password":  "p",
		}))
	})
	t.Run("api_key auth", func(t *testing.T) {
		assert.Error(t, h.ValidateCreateArgs(map[string]any{
			"urls":      []any{"http://es:9200"},
			"auth_type": "api_key",
		}))
		assert.NoError(t, h.ValidateCreateArgs(map[string]any{
			"urls":      []any{"http://es:9200"},
			"auth_type": "api_key",
			"api_key":   "abc",
		}))
		assert.NoError(t, h.ValidateCreateArgs(map[string]any{
			"urls":                  []any{"http://es:9200"},
			"auth_type":             "api_key",
			"api_key_credential_id": float64(99),
		}))
	})
	t.Run("unsupported auth_type", func(t *testing.T) {
		assert.Error(t, h.ValidateCreateArgs(map[string]any{
			"urls":      []any{"http://es:9200"},
			"auth_type": "bearer",
		}), "未知 auth_type 必须 fail-closed")
	})
}

func TestElasticsearchHandler_ApplyCreateArgsEncryptsSecrets(t *testing.T) {
	h := &elasticsearchHandler{}
	a := &asset_entity.Asset{Type: asset_entity.AssetTypeElasticsearch}
	err := h.ApplyCreateArgs(context.Background(), a, map[string]any{
		"urls":      []any{"http://es:9200"},
		"auth_type": "basic",
		"username":  "elastic",
		"password":  "plain-password",
	})
	require.NoError(t, err)
	cfg, err := a.GetElasticsearchConfig()
	require.NoError(t, err)
	assert.Equal(t, "elastic", cfg.Username)
	assert.NotEmpty(t, cfg.Password)
	assert.NotEqual(t, "plain-password", cfg.Password, "password 必须以密文落库")
	assert.Equal(t, int64(0), cfg.CredentialID, "inline password 必须清空 credential_id")
}

func TestElasticsearchHandler_ApplyCreateArgsEncryptsAPIKey(t *testing.T) {
	h := &elasticsearchHandler{}
	a := &asset_entity.Asset{Type: asset_entity.AssetTypeElasticsearch}
	err := h.ApplyCreateArgs(context.Background(), a, map[string]any{
		"urls":      []any{"http://es:9200"},
		"auth_type": "api_key",
		"api_key":   "plain-apikey",
	})
	require.NoError(t, err)
	cfg, err := a.GetElasticsearchConfig()
	require.NoError(t, err)
	assert.NotEmpty(t, cfg.APIKey)
	assert.NotEqual(t, "plain-apikey", cfg.APIKey, "api_key 必须以密文落库")
	assert.Equal(t, int64(0), cfg.APIKeyCredentialID)
}

func TestElasticsearchHandler_ApplyCreateArgsHTTPSImpliesTLS(t *testing.T) {
	h := &elasticsearchHandler{}
	a := &asset_entity.Asset{Type: asset_entity.AssetTypeElasticsearch}
	require.NoError(t, h.ApplyCreateArgs(context.Background(), a, map[string]any{
		"urls": []any{"https://es:9200"},
		// 不显式传 tls——表单里 https URL 必须自动启用。
	}))
	cfg, err := a.GetElasticsearchConfig()
	require.NoError(t, err)
	assert.True(t, cfg.TLS, "https URL 必须自动启用 TLS")
}

func TestElasticsearchHandler_ApplyUpdateArgsPreservesOmittedFields(t *testing.T) {
	h := &elasticsearchHandler{}
	a := &asset_entity.Asset{Type: asset_entity.AssetTypeElasticsearch}
	require.NoError(t, a.SetElasticsearchConfig(&asset_entity.ElasticsearchConfig{
		URLs:     []string{"http://old:9200"},
		AuthType: asset_entity.ElasticAuthBasic,
		Username: "elastic",
		Password: "encrypted-blob",
	}))
	// 不传 auth_type, username, password — 全部保留原值。
	require.NoError(t, h.ApplyUpdateArgs(context.Background(), a, map[string]any{
		"urls": []any{"http://new:9200"},
	}))
	cfg, err := a.GetElasticsearchConfig()
	require.NoError(t, err)
	assert.Equal(t, []string{"http://new:9200"}, cfg.URLs)
	assert.Equal(t, asset_entity.ElasticAuthBasic, cfg.AuthType, "未传的 auth_type 必须保留")
	assert.Equal(t, "elastic", cfg.Username, "未传的 username 必须保留")
	assert.Equal(t, "encrypted-blob", cfg.Password, "未传的 password 必须保留密文")
}

func TestElasticsearchHandler_ApplyUpdateArgsSwitchesToAPIKeyAuth(t *testing.T) {
	h := &elasticsearchHandler{}
	a := &asset_entity.Asset{Type: asset_entity.AssetTypeElasticsearch}
	require.NoError(t, a.SetElasticsearchConfig(&asset_entity.ElasticsearchConfig{
		URLs:         []string{"http://es:9200"},
		AuthType:     asset_entity.ElasticAuthBasic,
		Username:     "elastic",
		Password:     "encrypted-blob",
		CredentialID: 7,
	}))
	require.NoError(t, h.ApplyUpdateArgs(context.Background(), a, map[string]any{
		"auth_type": "api_key",
		"api_key":   "new-apikey",
	}))
	cfg, err := a.GetElasticsearchConfig()
	require.NoError(t, err)
	assert.Equal(t, asset_entity.ElasticAuthAPIKey, cfg.AuthType)
	assert.Equal(t, int64(0), cfg.CredentialID, "切换到 APIKey 模式必须清空 basic 的 credential_id")
	assert.NotEqual(t, "new-apikey", cfg.APIKey, "API key 必须加密")
}

func TestElasticsearchHandler_DefaultPolicy(t *testing.T) {
	h := &elasticsearchHandler{}
	p := h.DefaultPolicy()
	require.NotNil(t, p)
}

func TestElasticsearchHandler_AcceptsSshTunnelID(t *testing.T) {
	h := &elasticsearchHandler{}
	a := &asset_entity.Asset{Type: asset_entity.AssetTypeElasticsearch}
	require.NoError(t, h.ApplyCreateArgs(context.Background(), a, map[string]any{
		"urls":         []any{"https://es:9200"},
		"ssh_asset_id": float64(99),
	}))
	assert.Equal(t, int64(99), a.SSHTunnelID, "ssh_asset_id 必须写入顶层 SSHTunnelID")
	cfg, err := a.GetElasticsearchConfig()
	require.NoError(t, err)
	assert.Equal(t, int64(99), cfg.SSHAssetID, "ssh_asset_id 也必须写入 config.SSHAssetID(供 fingerprint)")
}

func TestAnyHTTPSURL(t *testing.T) {
	cases := map[string]bool{
		"https://es:9200": true,
		"HTTPS://ES:9200": true,
		"http://es:9200":  false,
		"es:9200":         false,
		"  https://es ":   true,
		" ftp://es ":      false,
		"":                false,
	}
	for url, want := range cases {
		got := anyHTTPSURL([]string{url})
		if got != want {
			t.Errorf("anyHTTPSURL(%q) = %v, want %v", url, got, want)
		}
	}
}

// TestNormalizeElasticsearchAuthType 锁定输入边界规范化:
// "BASIC" / "api_key" / "Api-Key" 等用户输入都映射到 "basic" / "apikey" 这两个
// 常量值。未规范化的值会让 ResolvePassword 选错分支,且和 builtin policy
// group 的字符串比较对不上。
func TestNormalizeElasticsearchAuthType(t *testing.T) {
	cases := []struct {
		in   string
		want string
		err  bool
	}{
		{"", asset_entity.ElasticAuthNone, false},
		{"none", asset_entity.ElasticAuthNone, false},
		{"  None  ", asset_entity.ElasticAuthNone, false},
		{"basic", asset_entity.ElasticAuthBasic, false},
		{"BASIC", asset_entity.ElasticAuthBasic, false},
		{"basic_auth", asset_entity.ElasticAuthBasic, false},
		{"api_key", asset_entity.ElasticAuthAPIKey, false},
		{"Api-Key", asset_entity.ElasticAuthAPIKey, false},
		{"apikey", asset_entity.ElasticAuthAPIKey, false},
		{"bearer", "", true},
		{"oauth", "", true},
	}
	for _, c := range cases {
		got, err := normalizeElasticsearchAuthType(c.in)
		if c.err {
			assert.Error(t, err, "in=%q should fail", c.in)
			continue
		}
		require.NoError(t, err, "in=%q", c.in)
		assert.Equal(t, c.want, got, "in=%q", c.in)
	}
}
