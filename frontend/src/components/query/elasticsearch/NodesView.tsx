import { useTranslation } from "react-i18next";
import type { ElasticsearchTabState } from "@/stores/elasticsearchStore";
import { EmptyState, LoadingBlock } from "./shared";

interface NodesViewProps {
  state: ElasticsearchTabState;
}

export function ElasticsearchNodesView({ state }: NodesViewProps) {
  const { t } = useTranslation();
  if (state.loadingNodes && state.nodes.length === 0) return <LoadingBlock />;
  if (state.nodes.length === 0) return <EmptyState text={t("query.empty")} />;
  return (
    <div className="p-4">
      <div className="overflow-x-auto rounded-md border bg-card">
        <table className="w-full text-sm">
          <thead className="bg-muted/40 text-xs uppercase text-muted-foreground">
            <tr>
              <th className="px-3 py-2 text-left">{t("query.elasticsearchNodeID")}</th>
              <th className="px-3 py-2 text-left">{t("query.elasticsearchNodeName")}</th>
              <th className="px-3 py-2 text-left">{t("query.elasticsearchNodeHost")}</th>
              <th className="px-3 py-2 text-left">{t("query.elasticsearchNodeRole")}</th>
              <th className="px-3 py-2 text-right">{t("query.elasticsearchNodeHeapUsed")}</th>
              <th className="px-3 py-2 text-right">{t("query.elasticsearchNodeDiskTotal")}</th>
              <th className="px-3 py-2 text-right">{t("query.elasticsearchNodeDocs")}</th>
            </tr>
          </thead>
          <tbody>
            {state.nodes.map((n) => (
              <tr key={n.nodeId} className="border-t">
                <td className="max-w-[260px] truncate px-3 py-1.5 font-mono text-xs">{n.nodeId}</td>
                <td className="px-3 py-1.5">{n.name || "—"}</td>
                <td className="px-3 py-1.5 font-mono text-xs">{n.host || "—"}</td>
                <td className="px-3 py-1.5 text-xs">{n.role || "—"}</td>
                <td className="px-3 py-1.5 text-right tabular-nums">
                  {n.heapUsedPercent !== undefined ? `${n.heapUsedPercent}%` : "—"}
                </td>
                <td className="px-3 py-1.5 text-right tabular-nums">
                  {n.diskTotalBytes !== undefined ? formatBytes(n.diskTotalBytes) : "—"}
                </td>
                <td className="px-3 py-1.5 text-right tabular-nums">{n.docsOnNode ?? "—"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

function formatBytes(b: number): string {
  if (b < 1024) return `${b} B`;
  const units = ["KB", "MB", "GB", "TB", "PB"];
  let v = b / 1024;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(1)} ${units[i]}`;
}
