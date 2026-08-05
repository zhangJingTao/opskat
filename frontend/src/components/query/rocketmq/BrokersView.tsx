import { useTranslation } from "react-i18next";
import type { RocketMQTabState } from "@/stores/rocketmqStore";
import { Info } from "lucide-react";

interface BrokersViewProps {
  state: RocketMQTabState;
}

export function RocketMQBrokersView({ state }: BrokersViewProps) {
  const { t } = useTranslation();
  return (
    <div className="p-4">
      {state.brokersNote && (
        <div className="mb-3 flex items-start gap-2 rounded-md border border-warning/40 bg-warning/10 p-2 text-xs text-warning-foreground">
          <Info className="mt-0.5 h-3.5 w-3.5 shrink-0" />
          <span>{state.brokersNote}</span>
        </div>
      )}
      <div className="overflow-x-auto rounded-md border bg-card">
        <table className="w-full text-sm">
          <thead className="bg-muted/40 text-xs uppercase text-muted-foreground">
            <tr>
              <th className="px-3 py-2 text-left">{t("query.rocketmqBrokerName")}</th>
              <th className="px-3 py-2 text-right">{t("query.rocketmqTopicCount")}</th>
              <th className="px-3 py-2 text-right">{t("query.rocketmqQueueCount")}</th>
              <th className="px-3 py-2 text-left">{t("query.rocketmqSampleTopics")}</th>
            </tr>
          </thead>
          <tbody>
            {state.brokers.length === 0 && (
              <tr>
                <td className="px-3 py-6 text-center text-muted-foreground" colSpan={4}>
                  {state.loadingBrokers ? t("query.loading") : t("query.empty")}
                </td>
              </tr>
            )}
            {state.brokers.map((b) => (
              <tr key={b.brokerName} className="border-t">
                <td className="px-3 py-1.5 font-mono">{b.brokerName}</td>
                <td className="px-3 py-1.5 text-right">{b.topicCount}</td>
                <td className="px-3 py-1.5 text-right">{b.queueCount}</td>
                <td className="px-3 py-1.5 text-xs text-muted-foreground">
                  {(b.sampleTopics || []).join(", ") || "—"}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
