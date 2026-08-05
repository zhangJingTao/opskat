import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Ban } from "lucide-react";
import { Button, ConfirmDialog } from "@opskat/ui";
import { type ElasticsearchTabState, useElasticsearchStore } from "@/stores/elasticsearchStore";
import { notifySuccess } from "@/lib/notify";
import { EmptyState, LoadingBlock } from "./shared";

interface TasksViewProps {
  tabId: string;
  state: ElasticsearchTabState;
}

export function ElasticsearchTasksView({ tabId, state }: TasksViewProps) {
  const { t } = useTranslation();
  const cancelTask = useElasticsearchStore((s) => s.cancelTask);
  const [confirmCancel, setConfirmCancel] = useState<string | null>(null);

  if (state.loadingTasks && state.tasks.length === 0) return <LoadingBlock />;
  if (state.tasks.length === 0) return <EmptyState text={t("query.empty")} />;
  return (
    <div className="p-4">
      <div className="overflow-x-auto rounded-md border bg-card">
        <table className="w-full text-sm">
          <thead className="bg-muted/40 text-xs uppercase text-muted-foreground">
            <tr>
              <th className="px-3 py-2 text-left">{t("query.elasticsearchTaskID")}</th>
              <th className="px-3 py-2 text-left">{t("query.elasticsearchTaskAction")}</th>
              <th className="px-3 py-2 text-left">{t("query.elasticsearchTaskNode")}</th>
              <th className="px-3 py-2 text-right">{t("query.elasticsearchTaskRunningTime")}</th>
              <th className="px-3 py-2 text-right" />
            </tr>
          </thead>
          <tbody>
            {state.tasks.map((task) => (
              <tr key={task.taskId} className="border-t">
                <td className="max-w-[260px] truncate px-3 py-1.5 font-mono text-xs">{task.taskId}</td>
                <td className="px-3 py-1.5 text-xs">{task.action || "—"}</td>
                <td className="px-3 py-1.5 font-mono text-xs">{task.node || "—"}</td>
                <td className="px-3 py-1.5 text-right tabular-nums">
                  {task.runningTimeInNanos !== undefined ? formatNanos(task.runningTimeInNanos) : "—"}
                </td>
                <td className="px-3 py-1.5 text-right">
                  {task.cancellable && (
                    <Button
                      size="sm"
                      variant="ghost"
                      className="h-6 px-1.5 text-xs text-destructive"
                      onClick={() => setConfirmCancel(task.taskId)}
                    >
                      <Ban className="h-3 w-3" />
                    </Button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {confirmCancel && (
        <ConfirmDialog
          open={true}
          onOpenChange={(o) => !o && setConfirmCancel(null)}
          title={t("query.elasticsearchCancelTask")}
          description={t("query.elasticsearchCancelTaskConfirmDesc", { id: confirmCancel })}
          onConfirm={async () => {
            await cancelTask(tabId, confirmCancel);
            notifySuccess(t("query.elasticsearchCancelTask"));
            setConfirmCancel(null);
          }}
        />
      )}
    </div>
  );
}

function formatNanos(ns: number): string {
  if (ns < 1_000) return `${ns} ns`;
  if (ns < 1_000_000) return `${(ns / 1_000).toFixed(1)} µs`;
  if (ns < 1_000_000_000) return `${(ns / 1_000_000).toFixed(1)} ms`;
  return `${(ns / 1_000_000_000).toFixed(1)} s`;
}
