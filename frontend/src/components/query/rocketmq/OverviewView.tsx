import { useTranslation } from "react-i18next";
import { type RocketMQTabState, type RocketMQTopicSummary } from "@/stores/rocketmqStore";
import { EmptyState, Info, LoadingBlock, Metric } from "./shared";

export function RocketMQOverviewView({ state }: { state: RocketMQTabState }) {
  const { t } = useTranslation();
  const overview = state.overview;
  if (state.loadingOverview && !overview) return <LoadingBlock />;
  if (!overview) return <EmptyState text={t("query.rocketmqNoOverview")} />;

  return (
    <div className="space-y-4 p-4">
      <div className="grid gap-3 md:grid-cols-3">
        <Metric label={t("query.rocketmqBrokerCount")} value={overview.brokerCount} />
        <Metric label={t("query.rocketmqTopicCount")} value={overview.topicCount} />
        <Metric label={t("query.rocketmqQueueCount")} value={overview.partitionCount} />
      </div>
      <div className="rounded-md border">
        <div className="grid grid-cols-2 gap-x-6 gap-y-3 p-4 text-sm md:grid-cols-3">
          <Info label={t("asset.rocketmqNameServers")} value={String(overview.assetId)} mono />
          <Info label={t("query.rocketmqTopicCount")} value={String(overview.topicCount)} mono />
          <Info label={t("query.rocketmqQueueCount")} value={String(overview.partitionCount)} mono />
        </div>
      </div>
      <RecentTopics topics={state.topics.slice(0, 8)} />
    </div>
  );
}

function RecentTopics({ topics }: { topics: RocketMQTopicSummary[] }) {
  const { t } = useTranslation();
  if (!topics.length) return null;
  return (
    <div className="rounded-md border">
      <div className="border-b px-3 py-2 text-xs font-semibold uppercase tracking-wide text-muted-foreground">
        {t("query.rocketmqTopics")}
      </div>
      <table className="w-full text-sm">
        <thead className="bg-muted/40 text-xs text-muted-foreground">
          <tr>
            <th className="px-3 py-2 text-left font-medium">{t("query.rocketmqTopic")}</th>
            <th className="px-3 py-2 text-right font-medium">{t("query.rocketmqQueues")}</th>
            <th className="px-3 py-2 text-right font-medium">{t("query.rocketmqPermission")}</th>
            <th className="px-3 py-2 text-right font-medium">{t("query.rocketmqOrder")}</th>
          </tr>
        </thead>
        <tbody>
          {topics.map((topic) => (
            <tr key={topic.name} className="border-t">
              <td className="max-w-[360px] truncate px-3 py-2 font-mono text-xs">{topic.name}</td>
              <td className="px-3 py-2 text-right tabular-nums">{topic.queueCount}</td>
              <td className="px-3 py-2 text-right">{topic.permission || "-"}</td>
              <td className="px-3 py-2 text-right">{topic.order ? "✓" : "-"}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
