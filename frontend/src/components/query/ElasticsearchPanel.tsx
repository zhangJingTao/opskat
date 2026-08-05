import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import {
  Activity,
  AlertCircle,
  Camera,
  Layers,
  Link2,
  ListChecks,
  ListTree,
  Loader2,
  RefreshCw,
  Shield,
  Server,
} from "lucide-react";
import { Button } from "@opskat/ui";
import { type ElasticsearchTabState, type ElasticsearchView, useElasticsearchStore } from "@/stores/elasticsearchStore";
import { ElasticsearchOverviewView } from "./elasticsearch/OverviewView";
import { ElasticsearchIndicesView } from "./elasticsearch/IndicesView";
import { ElasticsearchNodesView } from "./elasticsearch/NodesView";
import { ElasticsearchAliasesView } from "./elasticsearch/AliasesView";
import { ElasticsearchTemplatesView } from "./elasticsearch/TemplatesView";
import { ElasticsearchILMView } from "./elasticsearch/ILMView";
import { ElasticsearchSnapshotsView } from "./elasticsearch/SnapshotsView";
import { ElasticsearchTasksView } from "./elasticsearch/TasksView";

interface ElasticsearchPanelProps {
  tabId: string;
}

const VIEWS: { id: ElasticsearchView; icon: typeof Activity; labelKey: string }[] = [
  { id: "overview", icon: Activity, labelKey: "query.elasticsearchOverview" },
  { id: "indices", icon: ListTree, labelKey: "query.elasticsearchIndices" },
  { id: "nodes", icon: Server, labelKey: "query.elasticsearchNodes" },
  { id: "aliases", icon: Link2, labelKey: "query.elasticsearchAliases" },
  { id: "templates", icon: Layers, labelKey: "query.elasticsearchTemplates" },
  { id: "ilm", icon: Shield, labelKey: "query.elasticsearchILM" },
  { id: "snapshots", icon: Camera, labelKey: "query.elasticsearchSnapshots" },
  { id: "tasks", icon: ListChecks, labelKey: "query.elasticsearchTasks" },
];

export function ElasticsearchPanel({ tabId }: ElasticsearchPanelProps) {
  const { t } = useTranslation();
  const state = useElasticsearchStore((s) => s.states[tabId]);
  const ensureTab = useElasticsearchStore((s) => s.ensureTab);
  const setActiveView = useElasticsearchStore((s) => s.setActiveView);
  const loadOverview = useElasticsearchStore((s) => s.loadOverview);
  const loadIndices = useElasticsearchStore((s) => s.loadIndices);
  const loadNodes = useElasticsearchStore((s) => s.loadNodes);
  const loadAliases = useElasticsearchStore((s) => s.loadAliases);
  const loadTemplates = useElasticsearchStore((s) => s.loadTemplates);
  const loadILM = useElasticsearchStore((s) => s.loadILM);
  const loadSnapshotRepositories = useElasticsearchStore((s) => s.loadSnapshotRepositories);
  const loadTasks = useElasticsearchStore((s) => s.loadTasks);

  useEffect(() => {
    ensureTab(tabId);
    loadOverview(tabId);
    loadIndices(tabId);
    loadNodes(tabId);
    loadAliases(tabId);
    loadTemplates(tabId);
    loadILM(tabId);
    loadSnapshotRepositories(tabId);
    loadTasks(tabId);
  }, [
    ensureTab,
    loadOverview,
    loadIndices,
    loadNodes,
    loadAliases,
    loadTemplates,
    loadILM,
    loadSnapshotRepositories,
    loadTasks,
    tabId,
  ]);

  const current = state || defaultPanelState();
  const busy =
    current.loadingOverview ||
    current.loadingIndices ||
    current.loadingNodes ||
    current.loadingAliases ||
    current.loadingTemplates ||
    current.loadingILM ||
    current.loadingSnapshots ||
    current.loadingTasks;
  const activeLabel = t(VIEWS.find((v) => v.id === current.activeView)?.labelKey || "query.elasticsearchOverview");

  return (
    <div className="flex h-full w-full overflow-hidden">
      <aside className="w-52 shrink-0 border-r bg-muted/20">
        <div className="border-b px-3 py-2">
          <div className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">Elasticsearch</div>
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
                if (current.activeView === "indices") loadIndices(tabId);
                if (current.activeView === "nodes") loadNodes(tabId);
                if (current.activeView === "aliases") loadAliases(tabId);
                if (current.activeView === "templates") loadTemplates(tabId);
                if (current.activeView === "ilm") loadILM(tabId);
                if (current.activeView === "snapshots") loadSnapshotRepositories(tabId);
                if (current.activeView === "tasks") loadTasks(tabId);
              }}
            >
              {busy ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <RefreshCw className="h-3.5 w-3.5" />}
              {t("query.refreshTree")}
            </Button>
          </div>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto">
          {current.activeView === "overview" && <ElasticsearchOverviewView state={current} />}
          {current.activeView === "indices" && <ElasticsearchIndicesView tabId={tabId} state={current} />}
          {current.activeView === "nodes" && <ElasticsearchNodesView state={current} />}
          {current.activeView === "aliases" && <ElasticsearchAliasesView tabId={tabId} state={current} />}
          {current.activeView === "templates" && <ElasticsearchTemplatesView state={current} />}
          {current.activeView === "ilm" && <ElasticsearchILMView state={current} />}
          {current.activeView === "snapshots" && <ElasticsearchSnapshotsView state={current} />}
          {current.activeView === "tasks" && <ElasticsearchTasksView tabId={tabId} state={current} />}
        </div>
      </main>
    </div>
  );
}

function defaultPanelState(): ElasticsearchTabState {
  return {
    activeView: "overview",
    indices: [],
    indicesTotal: 0,
    indexSearch: "",
    search: { index: "", query: "", from: 0, size: 20 },
    indexDocument: { index: "", id: "", body: "" },
    createIndex: { name: "", shards: 1, replicas: 1 },
    nodes: [],
    aliases: [],
    templates: [],
    ilmPolicies: [],
    snapshotRepositories: [],
    tasks: [],
    loadingOverview: false,
    loadingIndices: false,
    loadingSearch: false,
    loadingNodes: false,
    loadingAliases: false,
    loadingTemplates: false,
    loadingILM: false,
    loadingSnapshots: false,
    loadingTasks: false,
    error: null,
  };
}
