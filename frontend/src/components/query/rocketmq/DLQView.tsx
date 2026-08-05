import { useTranslation } from "react-i18next";
import { Info } from "lucide-react";
import type { RocketMQTabState } from "@/stores/rocketmqStore";

interface DLQViewProps {
  state: RocketMQTabState;
}

export function RocketMQDLQView({ state }: DLQViewProps) {
  const { t } = useTranslation();
  return (
    <div className="p-4">
      {state.dlqNote && (
        <div className="mb-3 flex items-start gap-2 rounded-md border border-warning/40 bg-warning/10 p-2 text-xs text-warning-foreground">
          <Info className="mt-0.5 h-3.5 w-3.5 shrink-0" />
          <span>{state.dlqNote}</span>
        </div>
      )}
      <div className="overflow-x-auto rounded-md border bg-card">
        <table className="w-full text-sm">
          <thead className="bg-muted/40 text-xs uppercase text-muted-foreground">
            <tr>
              <th className="px-3 py-2 text-left">{t("query.rocketmqKind")}</th>
              <th className="px-3 py-2 text-left">{t("query.rocketmqTopic")}</th>
              <th className="px-3 py-2 text-left">{t("query.rocketmqOwnerGroup")}</th>
              <th className="px-3 py-2 text-right">{t("query.rocketmqQueueCount")}</th>
            </tr>
          </thead>
          <tbody>
            {state.dlqEntries.length === 0 && (
              <tr>
                <td className="px-3 py-6 text-center text-muted-foreground" colSpan={4}>
                  {state.loadingDLQ ? t("query.loading") : t("query.empty")}
                </td>
              </tr>
            )}
            {state.dlqEntries.map((e) => (
              <tr key={e.topic} className="border-t">
                <td className="px-3 py-1.5 text-xs uppercase">{e.kind}</td>
                <td className="px-3 py-1.5 font-mono">{e.topic}</td>
                <td className="px-3 py-1.5 font-mono text-xs">{e.ownerGroup}</td>
                <td className="px-3 py-1.5 text-right">{e.queueCount}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
