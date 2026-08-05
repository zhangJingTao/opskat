import { ElasticsearchIcon } from "@/components/asset/brand-icons";
import { registerAssetType } from "./_register";
import { ElasticsearchDetailInfoCard } from "@/components/asset/detail/ElasticsearchDetailInfoCard";
import { ElasticsearchConfigSection } from "@/components/asset/ElasticsearchConfigSection";

registerAssetType({
  type: "elasticsearch",
  icon: ElasticsearchIcon,
  aliases: ["elasticsearch"],
  label: "nav.elasticsearch",
  category: "middleware",
  canConnect: true,
  canConnectInNewTab: false,
  connectAction: "query",
  DetailInfoCard: ElasticsearchDetailInfoCard,
  ConfigSection: ElasticsearchConfigSection,
  testable: true,
  policy: {
    policyType: "elasticsearch",
    titleKey: "asset.elasticsearchPolicy",
    hintKey: "asset.elasticsearchPolicyHint",
    testPlaceholderKey: "asset.policyTestElasticsearchPlaceholder",
    fields: [
      {
        key: "allow_list",
        labelKey: "asset.elasticsearchPolicyAllowList",
        placeholderKey: "asset.elasticsearchPolicyPlaceholder",
        variant: "allow",
      },
      {
        key: "deny_list",
        labelKey: "asset.elasticsearchPolicyDenyList",
        placeholderKey: "asset.elasticsearchPolicyPlaceholder",
        variant: "deny",
      },
    ],
  },
});
