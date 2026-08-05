import type { CredentialFragment } from "./credentialConfig";
import { CONNECTION_DEFAULTS, parseConnectionFields, type ConnectionFormFields } from "./proxyConfig";

export interface RocketMQFormState extends ConnectionFormFields {
  nameServersText: string;
  namespace: string;
  groupName: string;
  accessKey: string;
  messagePreviewBytes: number;
  messageFetchLimit: number;
}

export const ROCKETMQ_DEFAULTS: RocketMQFormState = {
  nameServersText: "",
  namespace: "",
  groupName: "opskat",
  accessKey: "",
  messagePreviewBytes: 4096,
  messageFetchLimit: 50,
  ...CONNECTION_DEFAULTS,
};

export function rocketmqNameServers(nameServersText: string): string[] {
  return nameServersText
    .split(/[\n,]+/)
    .map((item) => item.trim())
    .filter(Boolean);
}

// RocketMQConfig 仅保留 SDK 真正消费的字段(SDK v2.1.2 admin / producer /
// pull consumer 不支持 TLS,也不支持 SOCKS5 / HTTP 代理):name_servers,
// namespace, group_name, ACL, ssh_asset_id。tls_* / proxy / proxy_chain
// 字段仍由 parseRocketMQConfig 兼容读取,但保存时不再写出 — 避免误导用户
// 看到一个无法生效的开关。
interface RocketMQConfig {
  name_servers: string[];
  namespace?: string;
  group_name?: string;
  access_key?: string;
  secret_key?: string;
  credential_id?: number;
  message_preview_bytes?: number;
  message_fetch_limit?: number;
  ssh_asset_id?: number;
  // 仅做向后兼容读取,不会再写出。
  tls?: boolean;
  tls_insecure?: boolean;
  tls_server_name?: string;
  tls_ca_file?: string;
  tls_cert_file?: string;
  tls_key_file?: string;
  proxy?: unknown;
  proxy_chain?: unknown;
}

export function buildRocketMQBaseConfig(state: RocketMQFormState): RocketMQConfig {
  const cfg: RocketMQConfig = {
    name_servers: rocketmqNameServers(state.nameServersText),
  };
  if (state.namespace.trim()) cfg.namespace = state.namespace.trim();
  if (state.groupName.trim()) cfg.group_name = state.groupName.trim();
  if (state.accessKey.trim()) cfg.access_key = state.accessKey.trim();
  if (state.messagePreviewBytes > 0) cfg.message_preview_bytes = state.messagePreviewBytes;
  if (state.messageFetchLimit > 0) cfg.message_fetch_limit = state.messageFetchLimit;
  if (state.connectionType === "jumphost" && state.sshTunnelId > 0) cfg.ssh_asset_id = state.sshTunnelId;
  return cfg;
}

export function appendRocketMQCredential(base: RocketMQConfig, cred: CredentialFragment): RocketMQConfig {
  if (cred.credential_id) base.credential_id = cred.credential_id;
  else if (cred.password) base.secret_key = cred.password;
  return base;
}

export function parseRocketMQConfig(configJSON: string, assetTunnelId = 0): RocketMQFormState {
  try {
    const cfg: RocketMQConfig = JSON.parse(configJSON || "{}");
    return {
      nameServersText: (cfg.name_servers || []).join("\n"),
      namespace: cfg.namespace || "",
      groupName: cfg.group_name || "opskat",
      accessKey: cfg.access_key || "",
      messagePreviewBytes: cfg.message_preview_bytes || 4096,
      messageFetchLimit: cfg.message_fetch_limit || 50,
      ...parseConnectionFields(undefined, assetTunnelId || cfg.ssh_asset_id || 0, undefined),
    };
  } catch {
    return { ...ROCKETMQ_DEFAULTS };
  }
}
