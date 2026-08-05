import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Trash2 } from "lucide-react";
import { Button, ConfirmDialog } from "@opskat/ui";
import { type ElasticsearchTabState, useElasticsearchStore } from "@/stores/elasticsearchStore";
import { notifySuccess } from "@/lib/notify";
import { EmptyState, LoadingBlock } from "./shared";

interface AliasesViewProps {
  tabId: string;
  state: ElasticsearchTabState;
}

export function ElasticsearchAliasesView({ tabId, state }: AliasesViewProps) {
  const { t } = useTranslation();
  const deleteAlias = useElasticsearchStore((s) => s.deleteAlias);
  const [confirmDelete, setConfirmDelete] = useState<{ index: string; name: string } | null>(null);

  if (state.loadingAliases && state.aliases.length === 0) return <LoadingBlock />;
  if (state.aliases.length === 0) return <EmptyState text={t("query.empty")} />;
  return (
    <div className="p-4">
      <div className="overflow-x-auto rounded-md border bg-card">
        <table className="w-full text-sm">
          <thead className="bg-muted/40 text-xs uppercase text-muted-foreground">
            <tr>
              <th className="px-3 py-2 text-left">{t("query.elasticsearchAliasIndex")}</th>
              <th className="px-3 py-2 text-left">{t("query.elasticsearchAliasName")}</th>
              <th className="px-3 py-2 text-left">{t("query.elasticsearchAliasWriteIndex")}</th>
              <th className="px-3 py-2 text-right" />
            </tr>
          </thead>
          <tbody>
            {state.aliases.map((a) => (
              <tr key={`${a.index}:${a.name}`} className="border-t">
                <td className="max-w-[280px] truncate px-3 py-1.5 font-mono text-xs">{a.index}</td>
                <td className="px-3 py-1.5 font-mono text-xs">{a.name}</td>
                <td className="px-3 py-1.5 text-xs">{a.isWriteIndex ? "✓" : "—"}</td>
                <td className="px-3 py-1.5 text-right">
                  <Button
                    size="sm"
                    variant="ghost"
                    className="h-6 px-1.5 text-xs text-destructive"
                    onClick={() => setConfirmDelete({ index: a.index, name: a.name })}
                  >
                    <Trash2 className="h-3 w-3" />
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {confirmDelete && (
        <ConfirmDialog
          open={true}
          onOpenChange={(o) => !o && setConfirmDelete(null)}
          title={t("query.elasticsearchDeleteAlias")}
          description={t("query.elasticsearchDeleteAliasConfirmDesc", {
            index: confirmDelete.index,
            name: confirmDelete.name,
          })}
          onConfirm={async () => {
            await deleteAlias(tabId, confirmDelete.index, confirmDelete.name);
            notifySuccess(t("query.elasticsearchDeleteAlias"));
            setConfirmDelete(null);
          }}
        />
      )}
    </div>
  );
}
