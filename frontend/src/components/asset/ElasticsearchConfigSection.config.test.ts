import { describe, it, expect } from "vitest";
import {
  ELASTICSEARCH_DEFAULTS,
  appendElasticsearchCredential,
  buildElasticsearchBaseConfig,
  elasticsearchAddresses,
  parseElasticsearchAuthType,
  parseElasticsearchConfig,
} from "./ElasticsearchConfigSection.config";

// Lock the JSON contract the frontend hands to the backend:
// - URL list lives under `urls` (NOT `addresses`)
// - auth_type is the backend constant one of `none` / `basic` / `apikey`
//   (NOT `api_key`; the form must never write it)
describe("ElasticsearchConfigSection JSON contract", () => {
  it("ELASTICSEARCH_DEFAULTS defaults to `none` so users see no-auth first", () => {
    // Default 选择 `none` 而不是 `basic`:开发集群(localhost:9200)往往无认证,
    // 把 basic 当作默认会让初次进表单就显示凭据框,误导用户去填——多一份误填
    // credential 的可能。Backend entity 把空字符串也归一为 none,所以表单默认
    // 与后端默认保持一致。
    expect(ELASTICSEARCH_DEFAULTS.authType).toBe("none");
  });

  it("buildElasticsearchBaseConfig writes `urls`, never `addresses`", () => {
    const out = buildElasticsearchBaseConfig({
      ...ELASTICSEARCH_DEFAULTS,
      addressesText: "https://es1.example.com:9200\nhttps://es2.example.com:9200",
    });
    expect(out.urls).toEqual(["https://es1.example.com:9200", "https://es2.example.com:9200"]);
    expect(out).not.toHaveProperty("addresses");
  });

  it("buildElasticsearchBaseConfig (none) writes no credential fields even when username is filled", () => {
    // 锁死:`none` 模式下绝不能把凭据字段写出。后端若收到 username 但 auth_type=none,
    // 走 Validate 会因为 username + 没 password 被判为不合规 basic,触发错误。
    const out = buildElasticsearchBaseConfig({
      ...ELASTICSEARCH_DEFAULTS,
      authType: "none",
      addressesText: "https://es.example.com",
      username: "should-not-be-written",
    });
    expect(out.auth_type).toBe("none");
    expect(out.username).toBeUndefined();
    expect(out.password).toBeUndefined();
    expect(out.credential_id).toBeUndefined();
    expect(out.api_key).toBeUndefined();
    expect(out.api_key_credential_id).toBeUndefined();
  });

  it("buildElasticsearchBaseConfig (basic) writes username only when non-empty", () => {
    const out = buildElasticsearchBaseConfig({
      ...ELASTICSEARCH_DEFAULTS,
      authType: "basic",
      addressesText: "https://es",
      username: "alice",
    });
    expect(out.auth_type).toBe("basic");
    expect(out.username).toBe("alice");
    // 凭据字段由 appendElasticsearchCredential 注入,这里只校验 base。
    expect(out.password).toBeUndefined();
  });

  it("buildElasticsearchBaseConfig (apikey) writes no password/username fields", () => {
    const out = buildElasticsearchBaseConfig({
      ...ELASTICSEARCH_DEFAULTS,
      authType: "apikey",
      addressesText: "https://es",
    });
    expect(out.auth_type).toBe("apikey");
    expect(out.username).toBeUndefined();
    expect(out.password).toBeUndefined();
  });

  it("appendElasticsearchCredential (apikey) routes to api_key branch", () => {
    const out = appendElasticsearchCredential(
      { urls: ["https://es.example.com"] },
      { password: "secret-key" },
      "apikey"
    );
    expect(out.api_key).toBe("secret-key");
    expect(out.api_key_credential_id).toBeUndefined();
    expect(out.password).toBeUndefined();
  });

  it("appendElasticsearchCredential (basic) routes to password/credential_id branch", () => {
    const out = appendElasticsearchCredential({ urls: ["https://es"] }, { password: "secret" }, "basic");
    expect(out.password).toBe("secret");
    expect(out.api_key).toBeUndefined();
    expect(out.credential_id).toBeUndefined();

    const out2 = appendElasticsearchCredential({ urls: ["https://es"] }, { credential_id: 42 }, "basic");
    expect(out2.credential_id).toBe(42);
    expect(out2.password).toBeUndefined();
  });

  it("appendElasticsearchCredential (none) drops the credential entirely — no api_key/password leak", () => {
    const out = appendElasticsearchCredential(
      { urls: ["https://es"] },
      { password: "should-be-dropped", credential_id: 99 },
      "none"
    );
    expect(out.password).toBeUndefined();
    expect(out.credential_id).toBeUndefined();
    expect(out.api_key).toBeUndefined();
    expect(out.api_key_credential_id).toBeUndefined();
  });

  it("elasticsearchAddresses splits on newline and comma and trims", () => {
    expect(elasticsearchAddresses("a\nb, c ,\n d")).toEqual(["a", "b", "c", "d"]);
  });

  it("parseElasticsearchConfig reads canonical `urls` and preserves auth_type", () => {
    const cfg = JSON.stringify({
      urls: ["https://es1", "https://es2"],
      auth_type: "apikey",
      api_key: "x",
    });
    const state = parseElasticsearchConfig(cfg);
    expect(state.addressesText).toBe("https://es1\nhttps://es2");
    expect(state.authType).toBe("apikey");
  });

  it("parseElasticsearchConfig preserves `auth_type: none` — does not coerce to basic", () => {
    const cfg = JSON.stringify({
      urls: ["http://localhost:9200"],
      auth_type: "none",
    });
    const state = parseElasticsearchConfig(cfg);
    expect(state.authType).toBe("none");
  });

  it("parseElasticsearchConfig falls back to legacy `addresses` for read-only compat", () => {
    const cfg = JSON.stringify({
      addresses: ["https://legacy"],
      auth_type: "basic",
      username: "u",
    });
    const state = parseElasticsearchConfig(cfg);
    expect(state.addressesText).toBe("https://legacy");
    expect(state.authType).toBe("basic");
    expect(state.username).toBe("u");
  });

  it("parseElasticsearchConfig normalizes legacy auth_type `api_key` to `apikey`", () => {
    const cfg = JSON.stringify({ urls: ["https://es"], auth_type: "api_key" });
    const state = parseElasticsearchConfig(cfg);
    expect(state.authType).toBe("apikey");
  });

  it("parseElasticsearchAuthType maps every supported shape", () => {
    expect(parseElasticsearchAuthType("none")).toBe("none");
    expect(parseElasticsearchAuthType("NONE")).toBe("none");
    expect(parseElasticsearchAuthType("basic")).toBe("basic");
    expect(parseElasticsearchAuthType("apikey")).toBe("apikey");
    expect(parseElasticsearchAuthType("api_key")).toBe("apikey");
    expect(parseElasticsearchAuthType("API_KEY")).toBe("apikey");
    // 缺省/未知值:落到默认值 `none`,而不是猜测 basic——避免打开老资产把凭据区
    // 错弹出来又留个空 password,误操作覆盖原资产配置。
    expect(parseElasticsearchAuthType(undefined)).toBe(ELASTICSEARCH_DEFAULTS.authType);
    expect(parseElasticsearchAuthType("")).toBe(ELASTICSEARCH_DEFAULTS.authType);
    expect(parseElasticsearchAuthType("oauth")).toBe(ELASTICSEARCH_DEFAULTS.authType);
  });
});
