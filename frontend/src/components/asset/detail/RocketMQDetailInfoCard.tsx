import { useTranslation } from "react-i18next";
import type { DetailInfoCardProps } from "@/lib/assetTypes/types";
import type { ProxyConfigJSON, ProxyChainJSON } from "../proxyConfig";
import {
  DetailGrid,
  DetailSection,
  InfoItem,
  ProxyChainDetailSection,
  ProxyDetailSection,
  TunnelInfo,
} from "./InfoItem";
import { ENABLED_VALUE, MASKED_SECRET, parseDetailConfig } from "./utils";

interface RocketMQConfig {
  name_servers?: string[];
  namespace?: string;
  group_name?: string;
  access_key?: string;
  credential_id?: number;
  tls?: boolean;
  ssh_asset_id?: number;
  message_preview_bytes?: number;
  message_fetch_limit?: number;
  proxy?: ProxyConfigJSON | null;
  proxy_chain?: ProxyChainJSON | null;
}

export function RocketMQDetailInfoCard({ asset, sshTunnelName }: DetailInfoCardProps) {
  const { t } = useTranslation();

  const cfg = parseDetailConfig<RocketMQConfig>(asset.Config);
  if (!cfg) return null;

  const tunnelName = sshTunnelName(asset.sshTunnelId || cfg.ssh_asset_id);

  return (
    <>
      <DetailSection title="RocketMQ">
        <DetailGrid>
          <InfoItem label={t("asset.rocketmqNameServers")} value={(cfg.name_servers || []).join(", ")} mono />
          {cfg.namespace && <InfoItem label={t("asset.rocketmqNamespace")} value={cfg.namespace} mono />}
          {cfg.group_name && <InfoItem label={t("asset.rocketmqGroupName")} value={cfg.group_name} mono />}
          {cfg.access_key && <InfoItem label={t("asset.rocketmqAccessKey")} value={cfg.access_key} mono />}
          {cfg.credential_id && <InfoItem label={t("asset.secretKey")} value={MASKED_SECRET} />}
          {cfg.tls && <InfoItem label={t("asset.tls")} value={ENABLED_VALUE} />}
          {cfg.message_fetch_limit ? (
            <InfoItem label={t("asset.rocketmqMessageFetchLimit")} value={String(cfg.message_fetch_limit)} mono />
          ) : null}
          {cfg.message_preview_bytes ? (
            <InfoItem label={t("asset.rocketmqMessagePreviewBytes")} value={String(cfg.message_preview_bytes)} mono />
          ) : null}
        </DetailGrid>
        {tunnelName && <TunnelInfo label={t("asset.sshTunnel")} name={tunnelName} />}
      </DetailSection>
      <ProxyDetailSection proxy={cfg.proxy} />
      <ProxyChainDetailSection chain={cfg.proxy_chain} resolveSshName={sshTunnelName} />
    </>
  );
}
