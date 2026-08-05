import { useTranslation } from "react-i18next";
import type { ElasticsearchTabState } from "@/stores/elasticsearchStore";
import { EmptyState, LoadingBlock } from "./shared";

interface SnapshotsViewProps {
  state: ElasticsearchTabState;
}

export function ElasticsearchSnapshotsView({ state }: SnapshotsViewProps) {
  const { t } = useTranslation();
  if (state.loadingSnapshots && state.snapshotRepositories.length === 0) return <LoadingBlock />;
  if (state.snapshotRepositories.length === 0) return <EmptyState text={t("query.empty")} />;
  return (
    <div className="p-4">
      <div className="overflow-x-auto rounded-md border bg-card">
        <table className="w-full text-sm">
          <thead className="bg-muted/40 text-xs uppercase text-muted-foreground">
            <tr>
              <th className="px-3 py-2 text-left">{t("query.elasticsearchSnapshotRepoName")}</th>
              <th className="px-3 py-2 text-left">{t("query.elasticsearchSnapshotRepoType")}</th>
            </tr>
          </thead>
          <tbody>
            {state.snapshotRepositories.map((r) => (
              <tr key={r.name} className="border-t">
                <td className="px-3 py-1.5 font-mono text-xs">{r.name}</td>
                <td className="px-3 py-1.5 text-xs">{r.type || "—"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
