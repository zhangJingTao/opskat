import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Loader2, Plus, Trash2, Send, RefreshCw as RefreshIcon, Eye } from "lucide-react";
import {
  Button,
  Input,
  Switch,
  Label,
  ConfirmDialog,
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@opskat/ui";
import { type RocketMQTabState, type RocketMQTopicSummary, useRocketMQStore } from "@/stores/rocketmqStore";
import { notifySuccess } from "@/lib/notify";
import { EmptyState, LoadingBlock } from "./shared";

interface TopicsViewProps {
  tabId: string;
  state: RocketMQTabState;
}

export function RocketMQTopicsView({ tabId, state }: TopicsViewProps) {
  const { t } = useTranslation();
  const setTopicSearch = useRocketMQStore((s) => s.setTopicSearch);
  const setIncludeInternal = useRocketMQStore((s) => s.setIncludeInternal);
  const loadTopics = useRocketMQStore((s) => s.loadTopics);

  const [createOpen, setCreateOpen] = useState(false);
  const [browseTopic, setBrowseTopic] = useState<string | null>(null);
  const [produceTopic, setProduceTopic] = useState<string | null>(null);
  const [confirmDelete, setConfirmDelete] = useState<string | null>(null);

  const topics = state.topics;
  const showLoading = state.loadingTopics && topics.length === 0;

  return (
    <div className="grid h-full grid-cols-[1fr_420px]">
      <section className="flex min-w-0 flex-col border-r">
        <div className="flex h-10 shrink-0 items-center gap-3 border-b px-3">
          <div className="relative min-w-0 flex-1">
            <Eye className="pointer-events-none absolute left-2 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
            <Input
              value={state.topicSearch}
              onChange={(e) => setTopicSearch(tabId, e.target.value)}
              placeholder={t("query.rocketmqFilterTopics")}
              className="h-7 pl-7 text-xs"
            />
          </div>
          <div className="flex shrink-0 items-center gap-2">
            <Switch
              checked={state.includeInternal}
              onCheckedChange={(v) => {
                setIncludeInternal(tabId, v);
                void loadTopics(tabId);
              }}
            />
            <Label className="text-xs text-muted-foreground">{t("query.rocketmqIncludeInternal")}</Label>
          </div>
          <Button size="sm" variant="outline" className="h-7 gap-1.5" onClick={() => loadTopics(tabId)}>
            {state.loadingTopics ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <RefreshIcon className="h-3.5 w-3.5" />
            )}
            {t("query.rocketmqRefreshTopics")}
          </Button>
          <Button size="sm" className="h-7 gap-1.5" onClick={() => setCreateOpen(true)}>
            <Plus className="h-3.5 w-3.5" />
            {t("query.rocketmqCreateTopic")}
          </Button>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto">
          {showLoading ? (
            <LoadingBlock />
          ) : topics.length === 0 ? (
            <EmptyState text={t("query.rocketmqNoTopics")} />
          ) : (
            <table className="w-full text-sm">
              <thead className="sticky top-0 bg-muted/40 text-xs text-muted-foreground">
                <tr>
                  <th className="px-3 py-2 text-left font-medium">{t("query.rocketmqTopic")}</th>
                  <th className="px-3 py-2 text-right font-medium">{t("query.rocketmqQueues")}</th>
                  <th className="px-3 py-2 text-right font-medium">{t("query.rocketmqPermission")}</th>
                  <th className="px-3 py-2 text-right font-medium">{t("query.rocketmqOrder")}</th>
                  <th className="px-3 py-2 text-right font-medium">Actions</th>
                </tr>
              </thead>
              <tbody>
                {topics.map((topic) => (
                  <TopicRow
                    key={topic.name}
                    topic={topic}
                    onBrowse={() => setBrowseTopic(topic.name)}
                    onProduce={() => setProduceTopic(topic.name)}
                    onDelete={() => setConfirmDelete(topic.name)}
                  />
                ))}
              </tbody>
            </table>
          )}
        </div>
      </section>

      <aside className="flex min-w-0 flex-col bg-muted/10">
        {browseTopic ? (
          <BrowsePanel tabId={tabId} topic={browseTopic} onClose={() => setBrowseTopic(null)} state={state} />
        ) : produceTopic ? (
          <ProducePanel
            tabId={tabId}
            topic={produceTopic}
            onClose={() => setProduceTopic(null)}
            onProduced={() => {
              setProduceTopic(null);
              void loadTopics(tabId);
            }}
          />
        ) : (
          <div className="flex h-full items-center justify-center p-6 text-sm text-muted-foreground">
            {t("asset.tabConnection")}
          </div>
        )}
      </aside>

      {createOpen && (
        <CreateTopicDialog
          tabId={tabId}
          onClose={() => setCreateOpen(false)}
          onCreated={() => {
            setCreateOpen(false);
            void loadTopics(tabId);
          }}
        />
      )}

      {confirmDelete && (
        <ConfirmDialog
          open={true}
          onOpenChange={(o) => !o && setConfirmDelete(null)}
          title={t("query.rocketmqDeleteTopic")}
          description={t("query.rocketmqDeleteTopicConfirmDesc", { topic: confirmDelete })}
          onConfirm={async () => {
            await useRocketMQStore.getState().deleteTopic(tabId, confirmDelete);
            setConfirmDelete(null);
          }}
        />
      )}
    </div>
  );
}

function TopicRow({
  topic,
  onBrowse,
  onProduce,
  onDelete,
}: {
  topic: RocketMQTopicSummary;
  onBrowse: () => void;
  onProduce: () => void;
  onDelete: () => void;
}) {
  const { t } = useTranslation();
  return (
    <tr className="border-t hover:bg-muted/30">
      <td className="max-w-[280px] truncate px-3 py-2 font-mono text-xs">{topic.name}</td>
      <td className="px-3 py-2 text-right tabular-nums">{topic.queueCount}</td>
      <td className="px-3 py-2 text-right">{topic.permission || "-"}</td>
      <td className="px-3 py-2 text-right">{topic.order ? "✓" : "-"}</td>
      <td className="px-3 py-2 text-right">
        <div className="inline-flex gap-1">
          <Button size="sm" variant="ghost" className="h-6 px-1.5 text-xs" onClick={onBrowse}>
            {t("query.rocketmqBrowseMessages")}
          </Button>
          <Button size="sm" variant="ghost" className="h-6 px-1.5 text-xs" onClick={onProduce}>
            <Send className="mr-1 h-3 w-3" />
            {t("query.rocketmqProduceMessage")}
          </Button>
          <Button size="sm" variant="ghost" className="h-6 px-1.5 text-xs text-destructive" onClick={onDelete}>
            <Trash2 className="h-3 w-3" />
          </Button>
        </div>
      </td>
    </tr>
  );
}

function BrowsePanel({
  tabId,
  topic,
  onClose,
  state,
}: {
  tabId: string;
  topic: string;
  onClose: () => void;
  state: RocketMQTabState;
}) {
  const { t } = useTranslation();
  const setBrowse = useRocketMQStore((s) => s.setBrowse);
  const browseMessages = useRocketMQStore((s) => s.browseMessages);

  // local browse state for this topic
  const localBrowse = state.browse.topic === topic ? state.browse : { ...state.browse, topic };

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex h-10 shrink-0 items-center justify-between border-b px-3">
        <div className="truncate text-sm font-semibold">
          {t("query.rocketmqBrowseMessages")} · <span className="font-mono">{topic}</span>
        </div>
        <Button size="sm" variant="ghost" className="h-7 px-2 text-xs" onClick={onClose}>
          ✕
        </Button>
      </div>
      <div className="flex shrink-0 flex-col gap-2 border-b p-3">
        <div className="grid grid-cols-3 gap-2">
          <div>
            <Label className="text-[10px] uppercase text-muted-foreground">{t("query.rocketmqBrowseQueue")}</Label>
            <Input
              value={localBrowse.queueId}
              onChange={(e) => setBrowse(tabId, { queueId: e.target.value })}
              className="h-7 text-xs"
            />
          </div>
          <div>
            <Label className="text-[10px] uppercase text-muted-foreground">
              {t("query.rocketmqBrowseStartOffset")}
            </Label>
            <Input
              value={localBrowse.startOffset}
              onChange={(e) => setBrowse(tabId, { startOffset: e.target.value })}
              className="h-7 text-xs"
            />
          </div>
          <div>
            <Label className="text-[10px] uppercase text-muted-foreground">{t("query.rocketmqBrowseNum")}</Label>
            <Input
              type="number"
              value={String(localBrowse.num)}
              onChange={(e) => setBrowse(tabId, { num: parseInt(e.target.value, 10) || 1 })}
              className="h-7 text-xs"
            />
          </div>
        </div>
        <Button
          size="sm"
          className="h-7"
          onClick={() => {
            if (state.browse.topic !== topic) setBrowse(tabId, { topic });
            setTimeout(() => void browseMessages(tabId), 0);
          }}
          disabled={state.loadingBrowse}
        >
          {state.loadingBrowse ? <Loader2 className="mr-1 h-3 w-3 animate-spin" /> : <Eye className="mr-1 h-3 w-3" />}
          {t("query.rocketmqBrowseMessages")}
        </Button>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto p-3">
        {state.loadingBrowse ? (
          <LoadingBlock />
        ) : state.browse.response && state.browse.topic === topic ? (
          <BrowseResult records={state.browse.response.records} hasMore={state.browse.response.hasMore} />
        ) : (
          <EmptyState text={t("query.rocketmqNoMessages")} />
        )}
      </div>
    </div>
  );
}

function BrowseResult({
  records,
  hasMore,
}: {
  records: import("@/stores/rocketmqStore").RocketMQMessage[];
  hasMore: boolean;
}) {
  const { t } = useTranslation();
  if (!records || records.length === 0) return <EmptyState text={t("query.rocketmqNoMessages")} />;
  return (
    <div className="space-y-2">
      {hasMore && <div className="text-[10px] uppercase text-muted-foreground">+more</div>}
      {records.map((msg) => (
        <div key={`${msg.queueId}-${msg.offset}`} className="rounded border bg-background p-2 text-xs">
          <div className="flex items-center justify-between text-[10px] text-muted-foreground">
            <span>
              Q{msg.queueId} · offset {msg.offset}
            </span>
            <span>{msg.msgId}</span>
          </div>
          {msg.tag && (
            <div className="mt-1 text-[10px]">
              <span className="rounded bg-muted px-1">tag: {msg.tag}</span>
              {msg.keys && <span className="ml-1 rounded bg-muted px-1">key: {msg.keys}</span>}
            </div>
          )}
          <pre className="mt-1 whitespace-pre-wrap break-all font-mono text-[11px]">
            {msg.body}
            {msg.bodyTruncated && (
              <span className="text-muted-foreground"> ({t("query.rocketmqMessageTruncated")})</span>
            )}
          </pre>
          <div className="mt-1 text-[10px] text-muted-foreground">
            {new Date(msg.bornTimestampMs).toLocaleString()} · {msg.bodyBytes}B
            {msg.retryTimes ? ` · ${t("query.rocketmqMessageRetryTimes")}: ${msg.retryTimes}` : ""}
          </div>
        </div>
      ))}
    </div>
  );
}

function ProducePanel({
  tabId,
  topic,
  onClose,
  onProduced,
}: {
  tabId: string;
  topic: string;
  onClose: () => void;
  onProduced: () => void;
}) {
  const { t } = useTranslation();
  const setProduce = useRocketMQStore((s) => s.setProduce);
  const produceMessage = useRocketMQStore((s) => s.produceMessage);
  const state = useRocketMQStore((s) => s.states[tabId]);
  const localProduce =
    state && state.produce.topic === topic ? state.produce : { topic, queueId: "", tag: "", keys: "", body: "" };

  const submit = async () => {
    if (state && state.produce.topic !== topic) setProduce(tabId, { topic });
    setTimeout(async () => {
      const resp = await produceMessage(tabId);
      if (resp) {
        notifySuccess(t("query.rocketmqProduceMessage"));
        onProduced();
      }
    }, 0);
  };

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex h-10 shrink-0 items-center justify-between border-b px-3">
        <div className="truncate text-sm font-semibold">
          {t("query.rocketmqProduceMessage")} · <span className="font-mono">{topic}</span>
        </div>
        <Button size="sm" variant="ghost" className="h-7 px-2 text-xs" onClick={onClose}>
          ✕
        </Button>
      </div>
      <div className="flex shrink-0 flex-col gap-3 border-b p-3">
        <div>
          <Label className="text-[10px] uppercase text-muted-foreground">{t("query.rocketmqBrowseQueue")}</Label>
          <Input
            value={localProduce.queueId}
            onChange={(e) => setProduce(tabId, { queueId: e.target.value })}
            placeholder="(auto)"
            className="h-7 text-xs"
          />
        </div>
        <div>
          <Label className="text-[10px] uppercase text-muted-foreground">{t("query.rocketmqMessageTag")}</Label>
          <Input
            value={localProduce.tag}
            onChange={(e) => setProduce(tabId, { tag: e.target.value })}
            className="h-7 text-xs"
          />
        </div>
        <div>
          <Label className="text-[10px] uppercase text-muted-foreground">{t("query.rocketmqMessageKey")}</Label>
          <Input
            value={localProduce.keys}
            onChange={(e) => setProduce(tabId, { keys: e.target.value })}
            className="h-7 text-xs"
          />
        </div>
        <div>
          <Label className="text-[10px] uppercase text-muted-foreground">{t("query.rocketmqMessageBody")}</Label>
          <textarea
            value={localProduce.body}
            onChange={(e) => setProduce(tabId, { body: e.target.value })}
            className="min-h-[120px] w-full rounded border bg-background px-2 py-1 font-mono text-xs"
          />
        </div>
        <Button size="sm" className="h-7" onClick={submit}>
          <Send className="mr-1 h-3 w-3" />
          {t("query.rocketmqProduceMessage")}
        </Button>
      </div>
    </div>
  );
}

function CreateTopicDialog({
  tabId,
  onClose,
  onCreated,
}: {
  tabId: string;
  onClose: () => void;
  onCreated: () => void;
}) {
  const { t } = useTranslation();
  const setCreateTopic = useRocketMQStore((s) => s.setCreateTopic);
  const createTopic = useRocketMQStore((s) => s.createTopic);
  const state = useRocketMQStore((s) => s.states[tabId]);
  const localCreate = state?.createTopic || { topic: "", queueNum: 4, order: false, permName: 6 };

  const submit = async () => {
    const resp = await createTopic(tabId);
    if (resp) {
      notifySuccess(t("query.rocketmqCreateTopic"));
      onCreated();
    }
  };

  return (
    <Dialog open={true} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("query.rocketmqCreateTopic")}</DialogTitle>
        </DialogHeader>
        <div className="space-y-3">
          <div>
            <Label className="text-[10px] uppercase text-muted-foreground">{t("query.rocketmqTopic")}</Label>
            <Input
              value={localCreate.topic}
              onChange={(e) => setCreateTopic(tabId, { topic: e.target.value })}
              className="h-7 text-xs"
            />
          </div>
          <div>
            <Label className="text-[10px] uppercase text-muted-foreground">{t("query.rocketmqQueues")}</Label>
            <Input
              type="number"
              value={String(localCreate.queueNum)}
              onChange={(e) => setCreateTopic(tabId, { queueNum: parseInt(e.target.value, 10) || 1 })}
              className="h-7 text-xs"
            />
          </div>
          <div className="flex items-center gap-2">
            <Switch checked={localCreate.order} onCheckedChange={(v) => setCreateTopic(tabId, { order: v })} />
            <Label className="text-xs">{t("query.rocketmqOrder")}</Label>
          </div>
        </div>
        <div className="mt-4 flex justify-end gap-2">
          <Button size="sm" variant="outline" className="h-7" onClick={onClose}>
            ✕
          </Button>
          <Button size="sm" className="h-7" onClick={submit}>
            {t("query.rocketmqCreateTopic")}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
