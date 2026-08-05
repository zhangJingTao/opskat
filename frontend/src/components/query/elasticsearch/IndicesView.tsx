import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Loader2, Plus, Trash2, Search, RefreshCw as RefreshIcon, FileUp } from "lucide-react";
import { Button, ConfirmDialog, Dialog, DialogContent, DialogHeader, DialogTitle, Input, Label } from "@opskat/ui";
import {
  type ElasticsearchIndexSummary,
  type ElasticsearchTabState,
  useElasticsearchStore,
} from "@/stores/elasticsearchStore";
import { notifySuccess } from "@/lib/notify";
import { EmptyState, HealthBadge, LoadingBlock } from "./shared";

interface IndicesViewProps {
  tabId: string;
  state: ElasticsearchTabState;
}

export function ElasticsearchIndicesView({ tabId, state }: IndicesViewProps) {
  const { t } = useTranslation();
  const setIndexSearch = useElasticsearchStore((s) => s.setIndexSearch);
  const loadIndices = useElasticsearchStore((s) => s.loadIndices);
  const setSearch = useElasticsearchStore((s) => s.setSearch);
  const setIndexDocument = useElasticsearchStore((s) => s.setIndexDocument);

  const [createOpen, setCreateOpen] = useState(false);
  const [searchIndex, setSearchIndex] = useState<string | null>(null);
  const [docIndex, setDocIndex] = useState<string | null>(null);
  const [confirmDelete, setConfirmDelete] = useState<string | null>(null);

  const indices = state.indices;
  const showLoading = state.loadingIndices && indices.length === 0;

  return (
    <div className="grid h-full grid-cols-[1fr_420px]">
      <section className="flex min-w-0 flex-col border-r">
        <div className="flex h-10 shrink-0 items-center gap-3 border-b px-3">
          <div className="relative min-w-0 flex-1">
            <Search className="pointer-events-none absolute left-2 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
            <Input
              value={state.indexSearch}
              onChange={(e) => setIndexSearch(tabId, e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") void loadIndices(tabId);
              }}
              placeholder={t("query.elasticsearchFilterIndices")}
              className="h-7 pl-7 text-xs"
            />
          </div>
          <Button size="sm" variant="outline" className="h-7 gap-1.5" onClick={() => loadIndices(tabId)}>
            {state.loadingIndices ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <RefreshIcon className="h-3.5 w-3.5" />
            )}
            {t("query.refreshTree")}
          </Button>
          <Button size="sm" className="h-7 gap-1.5" onClick={() => setCreateOpen(true)}>
            <Plus className="h-3.5 w-3.5" />
            {t("query.elasticsearchCreateIndex")}
          </Button>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto">
          {showLoading ? (
            <LoadingBlock />
          ) : indices.length === 0 ? (
            <EmptyState text={t("query.elasticsearchNoIndices")} />
          ) : (
            <table className="w-full text-sm">
              <thead className="sticky top-0 bg-muted/40 text-xs text-muted-foreground">
                <tr>
                  <th className="px-3 py-2 text-left font-medium">{t("query.elasticsearchIndexName")}</th>
                  <th className="px-3 py-2 text-left font-medium">{t("query.elasticsearchIndexHealth")}</th>
                  <th className="px-3 py-2 text-right font-medium">{t("query.elasticsearchIndexDocs")}</th>
                  <th className="px-3 py-2 text-right font-medium">{t("query.elasticsearchIndexStoreSize")}</th>
                  <th className="px-3 py-2 text-right font-medium">{t("query.elasticsearchIndexShards")}</th>
                  <th className="px-3 py-2 text-right font-medium" />
                </tr>
              </thead>
              <tbody>
                {indices.map((index) => (
                  <IndexRow
                    key={index.name}
                    index={index}
                    onSearch={() => {
                      setSearch(tabId, { index: index.name, from: 0 });
                      setDocIndex(null);
                      setSearchIndex(index.name);
                    }}
                    onIndexDoc={() => {
                      setIndexDocument(tabId, { index: index.name });
                      setSearchIndex(null);
                      setDocIndex(index.name);
                    }}
                    onDelete={() => setConfirmDelete(index.name)}
                  />
                ))}
              </tbody>
            </table>
          )}
        </div>
      </section>

      <aside className="flex min-w-0 flex-col bg-muted/10">
        {searchIndex ? (
          <SearchPanel tabId={tabId} index={searchIndex} state={state} onClose={() => setSearchIndex(null)} />
        ) : docIndex ? (
          <IndexDocumentPanel tabId={tabId} index={docIndex} state={state} onClose={() => setDocIndex(null)} />
        ) : (
          <div className="flex h-full items-center justify-center p-6 text-center text-sm text-muted-foreground">
            {t("query.elasticsearchNoDocuments")}
          </div>
        )}
      </aside>

      {createOpen && <CreateIndexDialog tabId={tabId} state={state} onClose={() => setCreateOpen(false)} />}

      {confirmDelete && (
        <ConfirmDialog
          open={true}
          onOpenChange={(o) => !o && setConfirmDelete(null)}
          title={t("query.elasticsearchDeleteIndex")}
          description={t("query.elasticsearchDeleteIndexConfirmDesc", { index: confirmDelete })}
          onConfirm={async () => {
            await useElasticsearchStore.getState().deleteIndex(tabId, confirmDelete);
            if (searchIndex === confirmDelete) setSearchIndex(null);
            if (docIndex === confirmDelete) setDocIndex(null);
            setConfirmDelete(null);
          }}
        />
      )}
    </div>
  );
}

function IndexRow({
  index,
  onSearch,
  onIndexDoc,
  onDelete,
}: {
  index: ElasticsearchIndexSummary;
  onSearch: () => void;
  onIndexDoc: () => void;
  onDelete: () => void;
}) {
  const { t } = useTranslation();
  return (
    <tr className="border-t hover:bg-muted/30">
      <td className="max-w-[260px] px-3 py-2">
        <div className="flex min-w-0 items-center gap-1.5">
          <span className="truncate font-mono text-xs">{index.name}</span>
          {index.isSystem && (
            <span className="shrink-0 rounded bg-muted px-1 text-[10px] uppercase text-muted-foreground">
              {t("query.elasticsearchSystemIndex")}
            </span>
          )}
        </div>
      </td>
      <td className="px-3 py-2">
        <HealthBadge health={index.health} />
      </td>
      <td className="px-3 py-2 text-right tabular-nums">{index.docCount}</td>
      <td className="px-3 py-2 text-right">{index.storeSize || "-"}</td>
      <td className="px-3 py-2 text-right tabular-nums">
        {index.primaryShards ?? "-"}
        {index.replicaShards !== undefined ? ` / ${index.replicaShards}` : ""}
      </td>
      <td className="px-3 py-2 text-right">
        <div className="inline-flex gap-1">
          <Button size="sm" variant="ghost" className="h-6 px-1.5 text-xs" onClick={onSearch}>
            <Search className="mr-1 h-3 w-3" />
            {t("query.elasticsearchSearchDocuments")}
          </Button>
          <Button size="sm" variant="ghost" className="h-6 px-1.5 text-xs" onClick={onIndexDoc}>
            <FileUp className="mr-1 h-3 w-3" />
            {t("query.elasticsearchIndexDocument")}
          </Button>
          <Button size="sm" variant="ghost" className="h-6 px-1.5 text-xs text-destructive" onClick={onDelete}>
            <Trash2 className="h-3 w-3" />
          </Button>
        </div>
      </td>
    </tr>
  );
}

function PanelHeader({ title, index, onClose }: { title: string; index: string; onClose: () => void }) {
  return (
    <div className="flex h-10 shrink-0 items-center justify-between border-b px-3">
      <div className="truncate text-sm font-semibold">
        {title} · <span className="font-mono">{index}</span>
      </div>
      <Button size="sm" variant="ghost" className="h-7 px-2 text-xs" onClick={onClose}>
        ✕
      </Button>
    </div>
  );
}

function SearchPanel({
  tabId,
  index,
  state,
  onClose,
}: {
  tabId: string;
  index: string;
  state: ElasticsearchTabState;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const setSearch = useElasticsearchStore((s) => s.setSearch);
  const searchDocuments = useElasticsearchStore((s) => s.searchDocuments);
  const search = state.search;
  const response = search.index === index ? search.response : undefined;

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <PanelHeader title={t("query.elasticsearchSearchDocuments")} index={index} onClose={onClose} />
      <div className="flex shrink-0 flex-col gap-2 border-b p-3">
        <div>
          <Label className="text-[10px] uppercase text-muted-foreground">{t("query.elasticsearchSearchQuery")}</Label>
          <textarea
            value={search.query}
            onChange={(e) => setSearch(tabId, { query: e.target.value })}
            placeholder={t("query.elasticsearchSearchQueryPlaceholder")}
            className="min-h-[96px] w-full rounded border bg-background px-2 py-1 font-mono text-xs"
          />
        </div>
        <div className="grid grid-cols-2 gap-2">
          <div>
            <Label className="text-[10px] uppercase text-muted-foreground">from</Label>
            <Input
              type="number"
              value={String(search.from)}
              onChange={(e) => setSearch(tabId, { from: Math.max(0, parseInt(e.target.value, 10) || 0) })}
              className="h-7 text-xs"
            />
          </div>
          <div>
            <Label className="text-[10px] uppercase text-muted-foreground">size</Label>
            <Input
              type="number"
              value={String(search.size)}
              onChange={(e) => setSearch(tabId, { size: Math.max(1, parseInt(e.target.value, 10) || 1) })}
              className="h-7 text-xs"
            />
          </div>
        </div>
        <Button size="sm" className="h-7" disabled={state.loadingSearch} onClick={() => void searchDocuments(tabId)}>
          {state.loadingSearch ? (
            <Loader2 className="mr-1 h-3 w-3 animate-spin" />
          ) : (
            <Search className="mr-1 h-3 w-3" />
          )}
          {t("query.elasticsearchSearchDocuments")}
        </Button>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto p-3">
        {state.loadingSearch ? (
          <LoadingBlock />
        ) : response ? (
          <SearchResult response={response} />
        ) : (
          <EmptyState text={t("query.elasticsearchNoDocuments")} />
        )}
      </div>
    </div>
  );
}

function SearchResult({ response }: { response: NonNullable<ElasticsearchTabState["search"]["response"]> }) {
  const { t } = useTranslation();
  if (response.error) {
    return (
      <div className="rounded border border-destructive/40 bg-destructive/10 p-2 text-xs text-destructive">
        {response.error}
      </div>
    );
  }
  const hits = response.hits || [];
  if (hits.length === 0) return <EmptyState text={t("query.elasticsearchNoDocuments")} />;
  return (
    <div className="space-y-2">
      <div className="text-[10px] uppercase text-muted-foreground">
        {t("query.elasticsearchSearchTotal", { total: response.total })}
      </div>
      {hits.map((hit, i) => (
        <pre key={i} className="overflow-x-auto rounded border bg-background p-2 font-mono text-[11px] leading-relaxed">
          {JSON.stringify(hit, null, 2)}
        </pre>
      ))}
    </div>
  );
}

function IndexDocumentPanel({
  tabId,
  index,
  state,
  onClose,
}: {
  tabId: string;
  index: string;
  state: ElasticsearchTabState;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const setIndexDocument = useElasticsearchStore((s) => s.setIndexDocument);
  const indexDocument = useElasticsearchStore((s) => s.indexDocument);
  const doc = state.indexDocument;

  const submit = async () => {
    const resp = await indexDocument(tabId);
    if (resp) {
      notifySuccess(t("query.elasticsearchIndexDocument"));
      setIndexDocument(tabId, { id: "", body: "" });
    }
  };

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <PanelHeader title={t("query.elasticsearchIndexDocument")} index={index} onClose={onClose} />
      <div className="flex shrink-0 flex-col gap-3 border-b p-3">
        <div>
          <Label className="text-[10px] uppercase text-muted-foreground">{t("query.elasticsearchDocumentID")}</Label>
          <Input
            value={doc.id}
            onChange={(e) => setIndexDocument(tabId, { id: e.target.value })}
            placeholder="(auto)"
            className="h-7 text-xs"
          />
        </div>
        <div>
          <Label className="text-[10px] uppercase text-muted-foreground">{t("query.elasticsearchDocumentBody")}</Label>
          <textarea
            value={doc.body}
            onChange={(e) => setIndexDocument(tabId, { body: e.target.value })}
            placeholder={t("query.elasticsearchDocumentBodyPlaceholder")}
            className="min-h-[160px] w-full rounded border bg-background px-2 py-1 font-mono text-xs"
          />
        </div>
        <Button size="sm" className="h-7" disabled={!doc.body.trim()} onClick={submit}>
          <FileUp className="mr-1 h-3 w-3" />
          {t("query.elasticsearchIndexDocument")}
        </Button>
      </div>
    </div>
  );
}

function CreateIndexDialog({
  tabId,
  state,
  onClose,
}: {
  tabId: string;
  state: ElasticsearchTabState;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const setCreateIndex = useElasticsearchStore((s) => s.setCreateIndex);
  const createIndex = useElasticsearchStore((s) => s.createIndex);
  const form = state.createIndex;

  const submit = async () => {
    const resp = await createIndex(tabId);
    if (resp) {
      notifySuccess(t("query.elasticsearchCreateIndex"));
      onClose();
    }
  };

  return (
    <Dialog open={true} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("query.elasticsearchCreateIndex")}</DialogTitle>
        </DialogHeader>
        <div className="space-y-3">
          <div>
            <Label className="text-[10px] uppercase text-muted-foreground">{t("query.elasticsearchIndexName")}</Label>
            <Input
              value={form.name}
              onChange={(e) => setCreateIndex(tabId, { name: e.target.value })}
              className="h-7 text-xs"
            />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <Label className="text-[10px] uppercase text-muted-foreground">
                {t("query.elasticsearchIndexShards")}
              </Label>
              <Input
                type="number"
                value={String(form.shards)}
                onChange={(e) => setCreateIndex(tabId, { shards: Math.max(1, parseInt(e.target.value, 10) || 1) })}
                className="h-7 text-xs"
              />
            </div>
            <div>
              <Label className="text-[10px] uppercase text-muted-foreground">
                {t("query.elasticsearchIndexReplicas")}
              </Label>
              <Input
                type="number"
                value={String(form.replicas)}
                onChange={(e) => setCreateIndex(tabId, { replicas: Math.max(0, parseInt(e.target.value, 10) || 0) })}
                className="h-7 text-xs"
              />
            </div>
          </div>
        </div>
        <div className="mt-4 flex justify-end gap-2">
          <Button size="sm" variant="outline" className="h-7" onClick={onClose}>
            {t("action.cancel")}
          </Button>
          <Button size="sm" className="h-7" disabled={!form.name.trim()} onClick={submit}>
            {t("query.elasticsearchCreateIndex")}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
