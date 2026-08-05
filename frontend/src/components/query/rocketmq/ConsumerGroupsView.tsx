import { useTranslation } from "react-i18next";
import { Info } from "lucide-react";
import type { RocketMQTabState } from "@/stores/rocketmqStore";

interface ConsumerGroupsViewProps {
  state: RocketMQTabState;
}

export function RocketMQConsumerGroupsView({ state }: ConsumerGroupsViewProps) {
  const { t } = useTranslation();
  return (
    <div className="p-4">
      {state.consumerGroupsNote && (
        <div className="mb-3 flex items-start gap-2 rounded-md border border-warning/40 bg-warning/10 p-2 text-xs text-warning-foreground">
          <Info className="mt-0.5 h-3.5 w-3.5 shrink-0" />
          <span>{state.consumerGroupsNote}</span>
        </div>
      )}
      <div className="overflow-x-auto rounded-md border bg-card">
        <table className="w-full text-sm">
          <thead className="bg-muted/40 text-xs uppercase text-muted-foreground">
            <tr>
              <th className="px-3 py-2 text-left">{t("query.rocketmqGroup")}</th>
              <th className="px-3 py-2 text-left">{t("query.rocketmqDLQTopic")}</th>
              <th className="px-3 py-2 text-left">{t("query.rocketmqRetryTopic")}</th>
              <th className="px-3 py-2 text-right">{t("query.rocketmqRetryMaxTimes")}</th>
              <th className="px-3 py-2 text-left">{t("query.rocketmqStatus")}</th>
            </tr>
          </thead>
          <tbody>
            {state.consumerGroups.length === 0 && (
              <tr>
                <td className="px-3 py-6 text-center text-muted-foreground" colSpan={5}>
                  {state.loadingConsumerGroups ? t("query.loading") : t("query.empty")}
                </td>
              </tr>
            )}
            {state.consumerGroups.map((g) => (
              <tr key={g.groupName} className="border-t">
                <td className="px-3 py-1.5 font-mono">{g.groupName}</td>
                <td className="px-3 py-1.5 font-mono text-xs">{g.dlqTopic || "—"}</td>
                <td className="px-3 py-1.5 font-mono text-xs">{g.retryTopic || "—"}</td>
                <td className="px-3 py-1.5 text-right">{g.retryMaxTimes}</td>
                <td className="px-3 py-1.5 text-xs">
                  <span
                    className={
                      g.consumeEnable
                        ? "rounded bg-success/15 px-1.5 py-0.5 text-success"
                        : "rounded bg-destructive/15 px-1.5 py-0.5 text-destructive"
                    }
                  >
                    {g.consumeEnable ? t("query.enabled") : t("query.disabled")}
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
