import { ConfigTabs } from "@/components/asset/ConfigTabs";
import { useConfigSection } from "@/components/asset/useConfigSection";
import { buildConfigGroups, type ConfigGroupSchema } from "@/components/asset/configFields";
import { useAssetCredential } from "./useAssetCredential";
import { resolveSaveCredential, resolveTestCredential } from "./credentialConfig";
import {
  appendRocketMQCredential,
  buildRocketMQBaseConfig,
  parseRocketMQConfig,
  ROCKETMQ_DEFAULTS,
  type RocketMQFormState,
} from "./RocketMQConfigSection.config";
import type { ConfigSectionProps } from "@/lib/assetTypes/formContract";

// 注意:RocketMQ SDK v2.1.2 不支持 TLS / SOCKS5 / HTTP 代理,因此没有 tls tab,
// 也不再有 proxy chain 输出。SSH 隧道仍受支持(走自定义 NsResolver + 本地端口转发)。
const ROCKETMQ_GROUPS: ConfigGroupSchema<RocketMQFormState>[] = [
  {
    key: "connection",
    label: "asset.tabConnection",
    fields: [
      {
        kind: "textarea",
        key: "nameServersText",
        label: "asset.rocketmqNameServers",
        required: true,
        placeholder: "10.0.0.1:9876\n10.0.0.2:9876",
        rows: 3,
      },
      { kind: "text", key: "namespace", label: "asset.rocketmqNamespace", placeholder: "MQ_INST_xxx" },
      { kind: "text", key: "groupName", label: "asset.rocketmqGroupName", placeholder: "opskat" },
      { kind: "text", key: "accessKey", label: "asset.rocketmqAccessKey" },
      { kind: "password" },
    ],
  },
  { key: "tunnel", label: "asset.tabTunnel", fields: [{ kind: "tunnel" }] },
  {
    key: "advanced",
    label: "asset.tabAdvanced",
    fields: [
      {
        kind: "row",
        fields: [
          {
            kind: "number",
            key: "messagePreviewBytes",
            label: "asset.rocketmqMessagePreviewBytes",
            min: 0,
            width: "flex-1",
          },
          {
            kind: "number",
            key: "messageFetchLimit",
            label: "asset.rocketmqMessageFetchLimit",
            min: 0,
            width: "flex-1",
          },
        ],
      },
    ],
  },
];

export function RocketMQConfigSection({ editAsset, onValidityChange, ref }: ConfigSectionProps) {
  const cred = useAssetCredential(editAsset);
  const { state, patch } = useConfigSection<RocketMQFormState>({
    ref,
    editAsset,
    onValidityChange,
    init: (a) => (a ? parseRocketMQConfig(a.Config, a.sshTunnelId || 0) : { ...ROCKETMQ_DEFAULTS }),
    validate: (s) => {
      const ok = !!s.nameServersText.trim();
      return {
        canTest: ok,
        canSave: ok,
        saveDisabledReason: ok ? "" : "asset.formMissingRocketMQNameServers",
      };
    },
    build: async (s, ctx) => ({
      configJSON: JSON.stringify(
        appendRocketMQCredential(
          buildRocketMQBaseConfig(s),
          await resolveSaveCredential(cred.value, ctx.encryptPassword)
        )
      ),
      sshTunnelId: s.connectionType === "jumphost" ? s.sshTunnelId : 0,
    }),
    buildTest: async (s) => ({
      assetType: "rocketmq",
      configJSON: JSON.stringify(
        appendRocketMQCredential(buildRocketMQBaseConfig(s), resolveTestCredential(cred.value))
      ),
      password: cred.value.password,
    }),
    deps: [cred.value],
  });

  const groups = buildConfigGroups(ROCKETMQ_GROUPS, { state, patch, ctx: { cred, editAsset } });
  return <ConfigTabs groups={groups} />;
}
