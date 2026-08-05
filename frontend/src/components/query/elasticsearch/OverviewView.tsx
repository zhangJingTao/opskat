import { useTranslation } from "react-i18next";
import { type ElasticsearchIndexSummary, type ElasticsearchTabState } from "@/stores/elasticsearchStore";
import { EmptyState, HealthBadge, Info, LoadingBlock, Metric } from "./shared";

export function ElasticsearchOverviewView({ state }: { state: ElasticsearchTabState }) {
  const { t } = useTranslation();
  const overview = state.overview;
  if (state.loadingOverview && !overview) return <LoadingBlock />;
  if (!overview) return <EmptyState text={t("query.elasticsearchNoOverview")} />;

  return (
    <div className="space-y-4 p-4">
      <div className="grid gap-3 md:grid-cols-3">
        <Metric label={t("query.elasticsearchNodeCount")} value={overview.nodeCount} />
        <Metric label={t("query.elasticsearchIndexCount")} value={overview.indexCount} />
        <Metric label={t("query.elasticsearchActiveShards")} value={overview.activeShards ?? "-"} />
      </div>
      <div className="rounded-md border">
        <div className="grid grid-cols-2 gap-x-6 gap-y-3 p-4 text-sm md:grid-cols-3">
          <Info label={t("query.elasticsearchClusterName")} value={overview.clusterName || "-"} mono />
          <div className="min-w-0">
            <div className="text-[11px] uppercase tracking-wide text-muted-foreground">
              {t("query.elasticsearchClusterStatus")}
            </div>
            <div className="mt-1">
              <HealthBadge health={overview.status} />
            </div>
          </div>
          <Info label={t("query.elasticsearchClusterUUID")} value={overview.clusterUuid || "-"} mono />
        </div>
      </div>
      <RecentIndices indices={state.indices.slice(0, 8)} />
    </div>
  );
}

function RecentIndices({ indices }: { indices: ElasticsearchIndexSummary[] }) {
  const { t } = useTranslation();
  if (!indices.length) return null;
  return (
    <div className="rounded-md border">
      <div className="border-b px-3 py-2 text-xs font-semibold uppercase tracking-wide text-muted-foreground">
        {t("query.elasticsearchIndices")}
      </div>
      <table className="w-full text-sm">
        <thead className="bg-muted/40 text-xs text-muted-foreground">
          <tr>
            <th className="px-3 py-2 text-left font-medium">{t("query.elasticsearchIndexName")}</th>
            <th className="px-3 py-2 text-left font-medium">{t("query.elasticsearchIndexHealth")}</th>
            <th className="px-3 py-2 text-right font-medium">{t("query.elasticsearchIndexDocs")}</th>
            <th className="px-3 py-2 text-right font-medium">{t("query.elasticsearchIndexStoreSize")}</th>
          </tr>
        </thead>
        <tbody>
          {indices.map((index) => (
            <tr key={index.name} className="border-t">
              <td className="max-w-[360px] truncate px-3 py-2 font-mono text-xs">{index.name}</td>
              <td className="px-3 py-2">
                <HealthBadge health={index.health} />
              </td>
              <td className="px-3 py-2 text-right tabular-nums">{index.docCount}</td>
              <td className="px-3 py-2 text-right">{index.storeSize || "-"}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
