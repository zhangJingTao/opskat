import { RocketmqIcon } from "@/components/asset/brand-icons";
import { registerAssetType } from "./_register";
import { RocketMQDetailInfoCard } from "@/components/asset/detail/RocketMQDetailInfoCard";
import { RocketMQConfigSection } from "@/components/asset/RocketMQConfigSection";

registerAssetType({
  type: "rocketmq",
  icon: RocketmqIcon,
  aliases: ["rocketmq"],
  label: "nav.rocketmq",
  category: "middleware",
  canConnect: true,
  canConnectInNewTab: false,
  connectAction: "query",
  DetailInfoCard: RocketMQDetailInfoCard,
  ConfigSection: RocketMQConfigSection,
  testable: true,
  policy: {
    policyType: "rocketmq",
    titleKey: "asset.rocketmqPolicy",
    hintKey: "asset.rocketmqPolicyHint",
    testPlaceholderKey: "asset.policyTestRocketMQPlaceholder",
    fields: [
      {
        key: "allow_list",
        labelKey: "asset.rocketmqPolicyAllowList",
        placeholderKey: "asset.rocketmqPolicyPlaceholder",
        variant: "allow",
      },
      {
        key: "deny_list",
        labelKey: "asset.rocketmqPolicyDenyList",
        placeholderKey: "asset.rocketmqPolicyPlaceholder",
        variant: "deny",
      },
    ],
  },
});
