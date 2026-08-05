import { ConfigTabs } from "@/components/asset/ConfigTabs";
import { useConfigSection } from "@/components/asset/useConfigSection";
import { buildConfigGroups, type ConfigGroupSchema } from "@/components/asset/configFields";
import { useAssetCredential } from "./useAssetCredential";
import { resolveSaveCredential, resolveTestCredential } from "./credentialConfig";
import { proxyChainValidationKey, resolveSaveProxyChainSecrets, resolveSaveProxyPassword } from "./proxyConfig";
import {
  appendElasticsearchCredential,
  buildElasticsearchBaseConfig,
  ELASTICSEARCH_DEFAULTS,
  parseElasticsearchConfig,
  type ElasticsearchFormState,
} from "./ElasticsearchConfigSection.config";
import type { ConfigSectionProps } from "@/lib/assetTypes/formContract";

const ELASTICSEARCH_GROUPS: ConfigGroupSchema<ElasticsearchFormState>[] = [
  {
    key: "connection",
    label: "asset.tabConnection",
    fields: [
      {
        kind: "textarea",
        key: "addressesText",
        label: "asset.elasticsearchUrls",
        required: true,
        placeholder: "https://es.example.com:9200",
        rows: 3,
      },
      {
        kind: "segmented",
        key: "authType",
        label: "asset.elasticsearchAuthType",
        options: [
          { value: "none", label: "asset.elasticsearchAuthNone" },
          { value: "basic", label: "asset.elasticsearchAuthBasic" },
          { value: "apikey", label: "asset.elasticsearchAuthApiKey" },
        ],
      },
      { kind: "text", key: "username", label: "asset.username", visibleWhen: (s) => s.authType === "basic" },
      { kind: "password", visibleWhen: (s) => s.authType !== "none" },
    ],
  },
  { key: "tunnel", label: "asset.tabTunnel", fields: [{ kind: "tunnel" }] },
  {
    key: "tls",
    label: "asset.tabTls",
    fields: [
      { kind: "switch", key: "tls", label: "asset.tls" },
      { kind: "switch", key: "tlsInsecure", label: "asset.tlsInsecure", visibleWhen: (s) => s.tls },
      {
        kind: "text",
        key: "tlsServerName",
        label: "asset.tlsServerName",
        placeholder: "es.example.com",
        visibleWhen: (s) => s.tls,
      },
      {
        kind: "text",
        key: "tlsCAFile",
        label: "asset.tlsCAFile",
        placeholder: "/path/to/ca.pem",
        visibleWhen: (s) => s.tls,
      },
      {
        kind: "text",
        key: "tlsCertFile",
        label: "asset.tlsCertFile",
        placeholder: "/path/to/client.crt",
        visibleWhen: (s) => s.tls,
      },
      {
        kind: "text",
        key: "tlsKeyFile",
        label: "asset.tlsKeyFile",
        placeholder: "/path/to/client.key",
        visibleWhen: (s) => s.tls,
      },
    ],
  },
  {
    key: "advanced",
    label: "asset.tabAdvanced",
    fields: [
      {
        kind: "row",
        fields: [
          {
            kind: "number",
            key: "requestTimeoutSeconds",
            label: "asset.elasticsearchRequestTimeout",
            min: 0,
            width: "flex-1",
          },
          {
            kind: "number",
            key: "maxResultWindow",
            label: "asset.elasticsearchMaxResultWindow",
            min: 0,
            width: "flex-1",
          },
        ],
      },
    ],
  },
];

export function ElasticsearchConfigSection({ editAsset, onValidityChange, ref }: ConfigSectionProps) {
  const cred = useAssetCredential(editAsset);
  const { state, patch } = useConfigSection<ElasticsearchFormState>({
    ref,
    editAsset,
    onValidityChange,
    init: (a) => (a ? parseElasticsearchConfig(a.Config, a.sshTunnelId || 0) : { ...ELASTICSEARCH_DEFAULTS }),
    validate: (s) => {
      const ok = !!s.addressesText.trim();
      const proxyChainError = proxyChainValidationKey(s.proxyChainLayers);
      const canUse = ok && !proxyChainError;
      return {
        canTest: canUse,
        canSave: canUse,
        saveDisabledReason: ok ? proxyChainError : "asset.formMissingElasticsearchAddresses",
      };
    },
    build: async (s, ctx) => ({
      configJSON: JSON.stringify(
        appendElasticsearchCredential(
          buildElasticsearchBaseConfig(
            s,
            await resolveSaveProxyPassword(s, ctx.encryptPassword),
            await resolveSaveProxyChainSecrets(s.proxyChainLayers, ctx.encryptPassword)
          ),
          await resolveSaveCredential(cred.value, ctx.encryptPassword),
          s.authType
        )
      ),
      sshTunnelId: s.connectionType === "jumphost" ? s.sshTunnelId : 0,
    }),
    buildTest: async (s) => ({
      assetType: "elasticsearch",
      configJSON: JSON.stringify(
        appendElasticsearchCredential(
          buildElasticsearchBaseConfig(
            s,
            s.proxyPassword,
            Object.fromEntries(
              s.proxyChainLayers.map((layer) => [layer.id, { password: layer.password, token: layer.token }])
            )
          ),
          resolveTestCredential(cred.value),
          s.authType
        )
      ),
      password: cred.value.password,
    }),
    deps: [cred.value],
  });

  const groups = buildConfigGroups(ELASTICSEARCH_GROUPS, { state, patch, ctx: { cred, editAsset } });
  return <ConfigTabs groups={groups} />;
}
