package asset_entity

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Lock the round-trip contract for the JSON the frontend sends. After the
// frontend rewrite, every Elasticsearch asset's Config JSON has:
//   - urls (NOT addresses)
//   - auth_type: "apikey" / "basic" / "none" — never "api_key"
// so any drift in the entity (json tag rename, accepted-value widening) is
// caught here.
func TestElasticsearchConfig_AcceptsUIJSONShape(t *testing.T) {
	// Simulate the exact JSON the frontend's buildElasticsearchBaseConfig emits.
	const uiJSON = `{
		"urls": ["https://es1.example.com:9200", "https://es2.example.com:9200"],
		"auth_type": "apikey",
		"api_key": "encrypted-blob-from-credential-svc",
		"request_timeout_seconds": 30,
		"max_result_window": 10000,
		"ssh_asset_id": 0,
		"tls": false
	}`

	a := &Asset{Type: AssetTypeElasticsearch, Config: uiJSON}
	cfg, err := a.GetElasticsearchConfig()
	require.NoError(t, err)

	assert.Equal(t, []string{"https://es1.example.com:9200", "https://es2.example.com:9200"}, cfg.URLs)
	assert.Equal(t, ElasticAuthAPIKey, cfg.AuthType)
	assert.Equal(t, "encrypted-blob-from-credential-svc", cfg.APIKey)

	// Validate must succeed without modification — proves the UI-emitted shape
	// passes through entity validation unchanged.
	require.NoError(t, a.validateElasticsearch())

	// Round-trip: write cfg back, re-read — URLs and auth_type survive.
	require.NoError(t, a.SetElasticsearchConfig(cfg))
	cfg2, err := a.GetElasticsearchConfig()
	require.NoError(t, err)
	assert.Equal(t, cfg.URLs, cfg2.URLs)
	assert.Equal(t, cfg.AuthType, cfg2.AuthType)
}

// Entity Validate must reject auth_type values the backend never stores —
// including the legacy `api_key` frontend value if it bypasses the assettype
// normalizer.
func TestElasticsearchConfig_ValidateRejectsUnknownAuthType(t *testing.T) {
	a := &Asset{Type: AssetTypeElasticsearch, Config: `{
		"urls": ["http://es:9200"],
		"auth_type": "oauth"
	}`}
	cfg, err := a.GetElasticsearchConfig()
	require.NoError(t, err)
	cfg.AuthType = "oauth"
	require.NoError(t, a.SetElasticsearchConfig(cfg))

	err = a.validateElasticsearch()
	assert.Error(t, err, "auth_type=oauth must fail entity Validate (fail-closed)")
}

// Entity Validate must reject empty urls.
func TestElasticsearchConfig_ValidateRequiresURLs(t *testing.T) {
	a := &Asset{Type: AssetTypeElasticsearch, Config: `{"urls": []}`}
	err := a.validateElasticsearch()
	assert.Error(t, err, "empty urls must fail entity Validate")
}

// APIKey mode: only api_key_credential_id is sufficient; inline api_key is
// also acceptable; both absent must fail.
func TestElasticsearchConfig_ValidateAPIKeyModes(t *testing.T) {
	cases := []struct {
		name    string
		cfg     string
		wantErr bool
	}{
		{
			name:    "inline api_key",
			cfg:     `{"urls":["http://es:9200"],"auth_type":"apikey","api_key":"x"}`,
			wantErr: false,
		},
		{
			name:    "credential_id",
			cfg:     `{"urls":["http://es:9200"],"auth_type":"apikey","api_key_credential_id":7}`,
			wantErr: false,
		},
		{
			name:    "missing both",
			cfg:     `{"urls":["http://es:9200"],"auth_type":"apikey"}`,
			wantErr: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := &Asset{Type: AssetTypeElasticsearch, Config: c.cfg}
			err := a.validateElasticsearch()
			if c.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// `none` / `basic` round-trip + Validate covers the rest of the UI-generated
// auth shapes. None mode must not require any credential field; basic mode
// requires username + (password OR credential_id).
//
// Crucial contract: round-trip must preserve the form's auth choice so the user
// selecting none never sees it silently coerced to basic on save→reload.
func TestElasticsearchConfig_ValidateNoneAndBasicModes(t *testing.T) {
	cases := []struct {
		name    string
		cfg     string
		wantErr bool
	}{
		{
			name:    "none no credentials",
			cfg:     `{"urls":["http://es:9200"],"auth_type":"none"}`,
			wantErr: false,
		},
		{
			name:    "basic inline password",
			cfg:     `{"urls":["http://es:9200"],"auth_type":"basic","username":"u","password":"p"}`,
			wantErr: false,
		},
		{
			name:    "basic credential_id only",
			cfg:     `{"urls":["http://es:9200"],"auth_type":"basic","username":"u","credential_id":3}`,
			wantErr: false,
		},
		{
			name:    "basic missing username",
			cfg:     `{"urls":["http://es:9200"],"auth_type":"basic","password":"p"}`,
			wantErr: true,
		},
		{
			name:    "basic missing both password and credential_id",
			cfg:     `{"urls":["http://es:9200"],"auth_type":"basic","username":"u"}`,
			wantErr: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := &Asset{Type: AssetTypeElasticsearch, Config: c.cfg}
			err := a.validateElasticsearch()
			if c.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			if c.wantErr {
				return
			}
			// Round-trip the auth shape: write cfg back, re-read, assert the auth
			// mode survives unchanged. Catches any drift in JSON tags / accepted
			// values that would silently coerce the form's choice.
			cfg, err := a.GetElasticsearchConfig()
			require.NoError(t, err)
			require.NoError(t, a.SetElasticsearchConfig(cfg))
			cfg2, err := a.GetElasticsearchConfig()
			require.NoError(t, err)
			assert.Equal(t, cfg.AuthType, cfg2.AuthType,
				"auth_type must survive SetElasticsearchConfig / Get round-trip")
			assert.Equal(t, cfg.URLs, cfg2.URLs)
		})
	}
}