import type { CredentialFragment } from "./credentialConfig";
import {
  CONNECTION_DEFAULTS,
  buildProxyChainJSON,
  buildProxyJSON,
  parseConnectionFields,
  type ConnectionFormFields,
  type ProxyChainJSON,
  type ProxyConfigJSON,
} from "./proxyConfig";

// Backend entity constants `asset_entity.ElasticAuth{None,Basic,APIKey}`
// = `"none" / "basic" / "apikey"`. Use the same values the backend stores —
// `api_key` is rejected by entity Validate (normalized to `apikey` only).
export type ElasticsearchAuthType = "none" | "basic" | "apikey";

export interface ElasticsearchFormState extends ConnectionFormFields {
  addressesText: string;
  authType: ElasticsearchAuthType;
  username: string;
  tls: boolean;
  tlsInsecure: boolean;
  tlsServerName: string;
  tlsCAFile: string;
  tlsCertFile: string;
  tlsKeyFile: string;
  requestTimeoutSeconds: number;
  maxResultWindow: number;
}

export const ELASTICSEARCH_DEFAULTS: ElasticsearchFormState = {
  addressesText: "",
  // Default to `none` — open ES dev clusters are common (localhost:9200), and
  // basic is too opinionated a default for prod-only deployments. Users with
  // security enabled must explicitly pick basic/apikey.
  authType: "none",
  username: "",
  tls: false,
  tlsInsecure: false,
  tlsServerName: "",
  tlsCAFile: "",
  tlsCertFile: "",
  tlsKeyFile: "",
  requestTimeoutSeconds: 30,
  maxResultWindow: 10000,
  ...CONNECTION_DEFAULTS,
};

export function elasticsearchAddresses(addressesText: string): string[] {
  return addressesText
    .split(/[\n,]+/)
    .map((item) => item.trim())
    .filter(Boolean);
}

interface ElasticsearchConfig {
  urls?: string[];
  // Legacy read-only field: older frontend versions wrote `addresses`. Accept it so
  // editing an old asset doesn't drop the URL list, but never write it on save.
  addresses?: string[];
  // Legacy assets may carry `api_key`; normalized on read, never written back.
  auth_type?: ElasticsearchAuthType | "api_key" | "none";
  username?: string;
  password?: string;
  credential_id?: number;
  api_key?: string;
  api_key_credential_id?: number;
  tls?: boolean;
  tls_insecure?: boolean;
  tls_server_name?: string;
  tls_ca_file?: string;
  tls_cert_file?: string;
  tls_key_file?: string;
  request_timeout_seconds?: number;
  max_result_window?: number;
  ssh_asset_id?: number;
  proxy?: ProxyConfigJSON;
  proxy_chain?: ProxyChainJSON;
}

export function buildElasticsearchBaseConfig(
  state: ElasticsearchFormState,
  proxyPassword = "",
  proxyChainSecrets?: Record<string, { password?: string; token?: string }>
): ElasticsearchConfig {
  // Save as `urls` (matches backend entity JSON tag `json:"urls"`); legacy `addresses`
  // is read-only — see parseElasticsearchConfig.
  const cfg: ElasticsearchConfig = {
    urls: elasticsearchAddresses(state.addressesText),
  };
  if (state.authType) cfg.auth_type = state.authType;
  // 凭据字段只在对应模式下写入:`none` 时连 username / credential_id / api_key 都
  // 不写——后端实体若看到 username 而 auth_type=none 会按"乱配"路径处理,导致配置
  // 一打开就显 "Basic 认证时 password 或 credential_id 不能为空"。
  if (state.authType === "basic" && state.username) cfg.username = state.username;
  if (state.tls) cfg.tls = true;
  if (state.tls && state.tlsInsecure) cfg.tls_insecure = true;
  if (state.tls && state.tlsServerName) cfg.tls_server_name = state.tlsServerName;
  if (state.tls && state.tlsCAFile) cfg.tls_ca_file = state.tlsCAFile;
  if (state.tls && state.tlsCertFile) cfg.tls_cert_file = state.tlsCertFile;
  if (state.tls && state.tlsKeyFile) cfg.tls_key_file = state.tlsKeyFile;
  if (state.requestTimeoutSeconds > 0) cfg.request_timeout_seconds = state.requestTimeoutSeconds;
  if (state.maxResultWindow > 0) cfg.max_result_window = state.maxResultWindow;
  if (state.connectionType === "jumphost" && state.sshTunnelId > 0) cfg.ssh_asset_id = state.sshTunnelId;
  const proxy = buildProxyJSON(state, proxyPassword);
  if (proxy) cfg.proxy = proxy;
  const proxyChain = buildProxyChainJSON(state.proxyChainLayers, proxyChainSecrets);
  if (proxyChain) cfg.proxy_chain = proxyChain;
  return cfg;
}

export function appendElasticsearchCredential(
  base: ElasticsearchConfig,
  cred: CredentialFragment,
  authType: ElasticsearchAuthType
): ElasticsearchConfig {
  // `none` 模式无凭据概念——credential_svc 即使返回了也不写,避免 save→read→save
  // 循环把随机占位 password 落到资产上,后端 reload 时误判。
  if (authType === "none") {
    return base;
  }
  if (authType === "apikey") {
    if (cred.credential_id) base.api_key_credential_id = cred.credential_id;
    else if (cred.password) base.api_key = cred.password;
  } else {
    if (cred.credential_id) base.credential_id = cred.credential_id;
    else if (cred.password) base.password = cred.password;
  }
  return base;
}

// parseElasticsearchAuthType 把任意后端写入的 auth_type 字符串归一为表单三态。
// `none` 必须保留——先前会把 unknown 当作 basic 兜底,导致打开"无认证"资产时
// 凭据区被错误显示成 Basic 模式。
export function parseElasticsearchAuthType(raw: string | undefined): ElasticsearchAuthType {
  const v = (raw || "").toLowerCase().trim();
  if (v === "api_key" || v === "apikey") return "apikey";
  if (v === "none") return "none";
  if (v === "basic") return "basic";
  // 缺省值:与 build 默认保持一致,而不是猜测 basic。
  return ELASTICSEARCH_DEFAULTS.authType;
}

export function parseElasticsearchConfig(configJSON: string, assetTunnelId = 0): ElasticsearchFormState {
  try {
    const cfg: ElasticsearchConfig = JSON.parse(configJSON || "{}");
    // Prefer canonical `urls`; fall back to legacy `addresses` for read-only compat.
    const urls = cfg.urls && cfg.urls.length > 0 ? cfg.urls : cfg.addresses;
    return {
      addressesText: (urls || []).join("\n"),
      authType: parseElasticsearchAuthType(cfg.auth_type),
      username: cfg.username || "",
      tls: cfg.tls || false,
      tlsInsecure: cfg.tls_insecure || false,
      tlsServerName: cfg.tls_server_name || "",
      tlsCAFile: cfg.tls_ca_file || "",
      tlsCertFile: cfg.tls_cert_file || "",
      tlsKeyFile: cfg.tls_key_file || "",
      requestTimeoutSeconds: cfg.request_timeout_seconds || 30,
      maxResultWindow: cfg.max_result_window || 10000,
      ...parseConnectionFields(cfg.proxy, assetTunnelId || cfg.ssh_asset_id || 0, cfg.proxy_chain),
    };
  } catch {
    return { ...ELASTICSEARCH_DEFAULTS };
  }
}
