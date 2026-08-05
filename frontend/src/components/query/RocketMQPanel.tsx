import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { Activity, ListTree, Server, Users, ShieldAlert, Loader2, RefreshCw, AlertCircle } from "lucide-react";
import { Button } from "@opskat/ui";
import { type RocketMQTabState, type RocketMQView, useRocketMQStore } from "@/stores/rocketmqStore";
import { RocketMQOverviewView } from "./rocketmq/OverviewView";
import { RocketMQTopicsView } from "./rocketmq/TopicsView";
import { RocketMQBrokersView } from "./rocketmq/BrokersView";
import { RocketMQConsumerGroupsView } from "./rocketmq/ConsumerGroupsView";
import { RocketMQDLQView } from "./rocketmq/DLQView";

interface RocketMQPanelProps {
  tabId: string;
}

const VIEWS: { id: RocketMQView; icon: typeof Activity; labelKey: string }[] = [
  { id: "overview", icon: Activity, labelKey: "query.rocketmqOverview" },
  { id: "topics", icon: ListTree, labelKey: "query.rocketmqTopics" },
  { id: "brokers", icon: Server, labelKey: "query.rocketmqBrokers" },
  { id: "consumerGroups", icon: Users, labelKey: "query.rocketmqConsumerGroups" },
  { id: "dlq", icon: ShieldAlert, labelKey: "query.rocketmqDLQ" },
];

export function RocketMQPanel({ tabId }: RocketMQPanelProps) {
  const { t } = useTranslation();
  const state = useRocketMQStore((s) => s.states[tabId]);
  const ensureTab = useRocketMQStore((s) => s.ensureTab);
  const setActiveView = useRocketMQStore((s) => s.setActiveView);
  const loadOverview = useRocketMQStore((s) => s.loadOverview);
  const loadTopics = useRocketMQStore((s) => s.loadTopics);
  const loadBrokers = useRocketMQStore((s) => s.loadBrokers);
  const loadConsumerGroups = useRocketMQStore((s) => s.loadConsumerGroups);
  const loadDLQ = useRocketMQStore((s) => s.loadDLQ);

  useEffect(() => {
    ensureTab(tabId);
    loadOverview(tabId);
    loadTopics(tabId);
    loadBrokers(tabId);
    loadConsumerGroups(tabId);
    loadDLQ(tabId);
  }, [ensureTab, loadOverview, loadTopics, loadBrokers, loadConsumerGroups, loadDLQ, tabId]);

  const current = state || defaultPanelState();
  const busy =
    current.loadingOverview ||
    current.loadingTopics ||
    current.loadingBrokers ||
    current.loadingConsumerGroups ||
    current.loadingDLQ;
  const activeLabel = t(VIEWS.find((v) => v.id === current.activeView)?.labelKey || "query.rocketmqOverview");

  return (
    <div className="flex h-full w-full overflow-hidden">
      <aside className="w-52 shrink-0 border-r bg-muted/20">
        <div className="border-b px-3 py-2">
          <div className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">RocketMQ</div>
        </div>
        <nav className="p-2">
          {VIEWS.map((view) => {
            const Icon = view.icon;
            const active = current.activeView === view.id;
            return (
              <button
                key={view.id}
                type="button"
                className={`flex h-8 w-full items-center gap-2 rounded-md px-2 text-left text-sm transition-colors ${
                  active ? "bg-background text-foreground shadow-sm" : "text-muted-foreground hover:bg-background/70"
                }`}
                onClick={() => setActiveView(tabId, view.id)}
              >
                <Icon className="h-4 w-4 shrink-0" />
                <span className="truncate">{t(view.labelKey)}</span>
              </button>
            );
          })}
        </nav>
      </aside>

      <main className="flex min-w-0 flex-1 flex-col">
        <div className="flex h-11 shrink-0 items-center justify-between border-b px-4">
          <div className="text-sm font-semibold">{activeLabel}</div>
          <div className="flex items-center gap-2">
            {current.error && (
              <span className="flex max-w-[480px] items-center gap-1 truncate text-xs text-destructive">
                <AlertCircle className="h-3.5 w-3.5 shrink-0" />
                <span className="truncate">{current.error}</span>
              </span>
            )}
            <Button
              variant="outline"
              size="sm"
              className="h-7 gap-1.5"
              onClick={() => {
                if (current.activeView === "overview") loadOverview(tabId);
                if (current.activeView === "topics") loadTopics(tabId);
                if (current.activeView === "brokers") loadBrokers(tabId);
                if (current.activeView === "consumerGroups") loadConsumerGroups(tabId);
                if (current.activeView === "dlq") loadDLQ(tabId);
              }}
            >
              {busy ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <RefreshCw className="h-3.5 w-3.5" />}
              {t("query.refreshTree")}
            </Button>
          </div>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto">
          {current.activeView === "overview" && <RocketMQOverviewView state={current} />}
          {current.activeView === "topics" && <RocketMQTopicsView tabId={tabId} state={current} />}
          {current.activeView === "brokers" && <RocketMQBrokersView state={current} />}
          {current.activeView === "consumerGroups" && <RocketMQConsumerGroupsView state={current} />}
          {current.activeView === "dlq" && <RocketMQDLQView state={current} />}
        </div>
      </main>
    </div>
  );
}

function defaultPanelState(): RocketMQTabState {
  return {
    activeView: "overview",
    topics: [],
    topicsTotal: 0,
    topicSearch: "",
    includeInternal: false,
    browse: { topic: "", queueId: "0", startOffset: "0", num: 10 },
    produce: { topic: "", queueId: "", tag: "", keys: "", body: "" },
    createTopic: { topic: "", queueNum: 4, order: false, permName: 6 },
    brokers: [],
    consumerGroups: [],
    dlqEntries: [],
    loadingOverview: false,
    loadingTopics: false,
    loadingTopicDetail: false,
    loadingBrowse: false,
    loadingBrokers: false,
    loadingConsumerGroups: false,
    loadingDLQ: false,
    error: null,
  };
}
