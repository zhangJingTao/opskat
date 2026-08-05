import { useTranslation } from "react-i18next";
import type { DetailInfoCardProps } from "@/lib/assetTypes/types";
import type { ProxyConfigJSON, ProxyChainJSON } from "../proxyConfig";
import { parseElasticsearchAuthType, type ElasticsearchAuthType } from "../ElasticsearchConfigSection.config";
import {
  DetailGrid,
  DetailSection,
  InfoItem,
  ProxyChainDetailSection,
  ProxyDetailSection,
  TunnelInfo,
} from "./InfoItem";
import { ENABLED_VALUE, MASKED_SECRET, parseDetailConfig } from "./utils";

interface ElasticsearchConfig {
  urls?: string[];
  // Legacy read-only: older assets may carry `addresses` in their JSON blob.
  addresses?: string[];
  auth_type?: string;
  username?: string;
  password?: string;
  credential_id?: number;
  api_key?: string;
  api_key_credential_id?: number;
  tls?: boolean;
  ssh_asset_id?: number;
  request_timeout_seconds?: number;
  max_result_window?: number;
  proxy?: ProxyConfigJSON | null;
  proxy_chain?: ProxyChainJSON | null;
}

export function ElasticsearchDetailInfoCard({ asset, sshTunnelName }: DetailInfoCardProps) {
  const { t } = useTranslation();

  const cfg = parseDetailConfig<ElasticsearchConfig>(asset.Config);
  if (!cfg) return null;

  const tunnelName = sshTunnelName(asset.sshTunnelId || cfg.ssh_asset_id);
  // Reuse the form-side `parseElasticsearchAuthType` so detail and form stay
  // in sync — both default to `none` for missing/unknown values (matching
  // backend entity's `none` semantics), and both normalize legacy `api_key`.
  const authType: ElasticsearchAuthType = parseElasticsearchAuthType(cfg.auth_type);

  // Prefer canonical `urls`; fall back to legacy `addresses` for older assets.
  const urls = cfg.urls && cfg.urls.length > 0 ? cfg.urls : cfg.addresses;

  return (
    <>
      <DetailSection title="Elasticsearch">
        <DetailGrid>
          <InfoItem label={t("asset.elasticsearchUrls")} value={(urls || []).join(", ")} mono />
          <InfoItem
            label={t("asset.elasticsearchAuthType")}
            value={
              authType === "none"
                ? t("asset.elasticsearchAuthNone")
                : authType === "apikey"
                  ? t("asset.elasticsearchAuthApiKey")
                  : t("asset.elasticsearchAuthBasic")
            }
            mono
          />
          {authType === "basic" && cfg.username && <InfoItem label={t("asset.username")} value={cfg.username} mono />}
          {authType === "basic" && (cfg.password || cfg.credential_id) && (
            <InfoItem label={t("asset.password")} value={MASKED_SECRET} />
          )}
          {authType === "apikey" && (cfg.api_key || cfg.api_key_credential_id) && (
            <InfoItem label={t("asset.apiKey")} value={MASKED_SECRET} />
          )}
          {cfg.tls && <InfoItem label={t("asset.tls")} value={ENABLED_VALUE} />}
          {cfg.request_timeout_seconds ? (
            <InfoItem label={t("asset.elasticsearchRequestTimeout")} value={String(cfg.request_timeout_seconds)} mono />
          ) : null}
          {cfg.max_result_window ? (
            <InfoItem label={t("asset.elasticsearchMaxResultWindow")} value={String(cfg.max_result_window)} mono />
          ) : null}
        </DetailGrid>
        {tunnelName && <TunnelInfo label={t("asset.sshTunnel")} name={tunnelName} />}
      </DetailSection>
      <ProxyDetailSection proxy={cfg.proxy} />
      <ProxyChainDetailSection chain={cfg.proxy_chain} resolveSshName={sshTunnelName} />
    </>
  );
}
