import { create } from "zustand";
import {
  ElasticsearchClusterOverview,
  ElasticsearchCreateIndex,
  ElasticsearchDeleteAlias,
  ElasticsearchDeleteIndex,
  ElasticsearchIndexDocument,
  ElasticsearchListIndices,
  ElasticsearchSearchDocuments,
  ElasticsearchListNodes,
  ElasticsearchListAliases,
  ElasticsearchListIndexTemplates,
  ElasticsearchListILMPolicies,
  ElasticsearchListSnapshotRepositories,
  ElasticsearchListTasks,
  ElasticsearchCancelTask,
  ElasticsearchBulk,
  ElasticsearchRefreshIndex,
  ElasticsearchFlushIndex,
  ElasticsearchCloseIndex,
  ElasticsearchOpenIndex,
} from "../../wailsjs/go/elasticsearch/Elasticsearch";
import { elasticsearch_svc } from "../../wailsjs/go/models";
import { registerTabCloseHook, useTabStore, type QueryTabMeta } from "./tabStore";

export type ElasticsearchView =
  | "overview"
  | "indices"
  | "nodes"
  | "aliases"
  | "templates"
  | "ilm"
  | "snapshots"
  | "tasks";

export interface ElasticsearchClusterOverviewInfo {
  assetId: number;
  clusterName: string;
  clusterUuid?: string;
  status: string;
  nodeCount: number;
  indexCount: number;
  activeShards?: number;
}

export interface ElasticsearchIndexSummary {
  name: string;
  health?: string;
  status?: string;
  docCount: number;
  storeSize?: string;
  primaryShards?: number;
  replicaShards?: number;
  isSystem: boolean;
}

export interface ElasticsearchIndexListResponse {
  indices: ElasticsearchIndexSummary[];
  total: number;
  page: number;
  pageSize: number;
}

export interface ElasticsearchSearchResponse {
  index: string;
  total: number;
  from: number;
  size: number;
  hits?: unknown[];
  error?: string;
}

export interface ElasticsearchSearchState {
  index: string;
  query: string;
  from: number;
  size: number;
  response?: ElasticsearchSearchResponse;
}

export interface ElasticsearchIndexDocumentState {
  index: string;
  id: string;
  body: string;
}

export interface ElasticsearchCreateIndexState {
  name: string;
  shards: number;
  replicas: number;
}

export interface ElasticsearchNode {
  nodeId: string;
  name?: string;
  host?: string;
  role?: string;
  heapUsedPercent?: number;
  diskTotalBytes?: number;
  docsOnNode?: number;
}

export interface ElasticsearchAlias {
  index: string;
  name: string;
  isWriteIndex?: boolean;
}

export interface ElasticsearchIndexTemplate {
  name: string;
  indexPatterns?: string[];
  composedOf?: string[];
  priority?: number;
  version?: number;
}

export interface ElasticsearchILMPolicy {
  name: string;
  policy?: unknown;
}

export interface ElasticsearchSnapshotRepository {
  name: string;
  type?: string;
}

export interface ElasticsearchTask {
  taskId: string;
  action?: string;
  node?: string;
  runningTimeInNanos?: number;
  cancellable: boolean;
}

export interface ElasticsearchTabState {
  activeView: ElasticsearchView;
  overview?: ElasticsearchClusterOverviewInfo;
  indices: ElasticsearchIndexSummary[];
  indicesTotal: number;
  indexSearch: string;
  selectedIndex?: string;
  search: ElasticsearchSearchState;
  indexDocument: ElasticsearchIndexDocumentState;
  createIndex: ElasticsearchCreateIndexState;
  nodes: ElasticsearchNode[];
  aliases: ElasticsearchAlias[];
  templates: ElasticsearchIndexTemplate[];
  ilmPolicies: ElasticsearchILMPolicy[];
  snapshotRepositories: ElasticsearchSnapshotRepository[];
  tasks: ElasticsearchTask[];
  loadingOverview: boolean;
  loadingIndices: boolean;
  loadingSearch: boolean;
  loadingNodes: boolean;
  loadingAliases: boolean;
  loadingTemplates: boolean;
  loadingILM: boolean;
  loadingSnapshots: boolean;
  loadingTasks: boolean;
  error: string | null;
}

function defaultSearch(): ElasticsearchSearchState {
  return { index: "", query: "", from: 0, size: 20 };
}

function defaultIndexDocument(): ElasticsearchIndexDocumentState {
  return { index: "", id: "", body: "" };
}

function defaultCreateIndex(): ElasticsearchCreateIndexState {
  return { name: "", shards: 1, replicas: 1 };
}

function defaultState(): ElasticsearchTabState {
  return {
    activeView: "overview",
    indices: [],
    indicesTotal: 0,
    indexSearch: "",
    search: defaultSearch(),
    indexDocument: defaultIndexDocument(),
    createIndex: defaultCreateIndex(),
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

interface ElasticsearchStoreState {
  states: Record<string, ElasticsearchTabState>;

  ensureTab: (tabId: string) => void;
  setActiveView: (tabId: string, view: ElasticsearchView) => void;

  loadOverview: (tabId: string) => Promise<void>;
  loadIndices: (tabId: string) => Promise<void>;
  loadNodes: (tabId: string) => Promise<void>;
  loadAliases: (tabId: string) => Promise<void>;
  loadTemplates: (tabId: string) => Promise<void>;
  loadILM: (tabId: string) => Promise<void>;
  loadSnapshotRepositories: (tabId: string) => Promise<void>;
  loadTasks: (tabId: string) => Promise<void>;

  setIndexSearch: (tabId: string, value: string) => void;
  setSearch: (tabId: string, patch: Partial<ElasticsearchSearchState>) => void;
  setIndexDocument: (tabId: string, patch: Partial<ElasticsearchIndexDocumentState>) => void;
  setCreateIndex: (tabId: string, patch: Partial<ElasticsearchCreateIndexState>) => void;

  searchDocuments: (tabId: string) => Promise<void>;
  indexDocument: (tabId: string) => Promise<{ index: string; id: string; result: string } | null>;
  createIndex: (tabId: string) => Promise<{ index: string; message: string } | null>;
  deleteIndex: (tabId: string, index: string) => Promise<void>;
  cancelTask: (tabId: string, taskId: string) => Promise<void>;
  refreshIndex: (tabId: string, index: string) => Promise<void>;
  flushIndex: (tabId: string, index: string) => Promise<void>;
  closeIndex: (tabId: string, index: string) => Promise<void>;
  openIndex: (tabId: string, index: string) => Promise<void>;
  bulkIndex: (tabId: string, index: string, ops: string[]) => Promise<{ tookMs: number; errors: boolean } | null>;
  deleteAlias: (tabId: string, index: string, name: string) => Promise<void>;
}

function getElasticsearchAssetId(tabId: string): number | null {
  const tab = useTabStore.getState().tabs.find((t) => t.id === tabId);
  if (!tab || tab.type !== "query") return null;
  return (tab.meta as QueryTabMeta).assetId;
}

export const useElasticsearchStore = create<ElasticsearchStoreState>((set, get) => ({
  states: {},

  ensureTab: (tabId) => {
    if (get().states[tabId]) return;
    set((s) => ({ states: { ...s.states, [tabId]: defaultState() } }));
  },

  setActiveView: (tabId, view) => {
    get().ensureTab(tabId);
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], activeView: view } } }));
  },

  setIndexSearch: (tabId, value) => {
    get().ensureTab(tabId);
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], indexSearch: value } } }));
  },

  setSearch: (tabId, patch) => {
    get().ensureTab(tabId);
    set((s) => ({
      states: {
        ...s.states,
        [tabId]: { ...s.states[tabId], search: { ...s.states[tabId].search, ...patch } },
      },
    }));
  },

  setIndexDocument: (tabId, patch) => {
    get().ensureTab(tabId);
    set((s) => ({
      states: {
        ...s.states,
        [tabId]: { ...s.states[tabId], indexDocument: { ...s.states[tabId].indexDocument, ...patch } },
      },
    }));
  },

  setCreateIndex: (tabId, patch) => {
    get().ensureTab(tabId);
    set((s) => ({
      states: {
        ...s.states,
        [tabId]: { ...s.states[tabId], createIndex: { ...s.states[tabId].createIndex, ...patch } },
      },
    }));
  },

  loadOverview: async (tabId) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return;
    get().ensureTab(tabId);
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], loadingOverview: true } } }));
    try {
      const overview = (await ElasticsearchClusterOverview(assetId)) as ElasticsearchClusterOverviewInfo;
      set((s) => ({
        states: { ...s.states, [tabId]: { ...s.states[tabId], overview, loadingOverview: false, error: null } },
      }));
    } catch (err) {
      set((s) => ({
        states: { ...s.states, [tabId]: { ...s.states[tabId], loadingOverview: false, error: String(err) } },
      }));
    }
  },

  loadIndices: async (tabId) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return;
    get().ensureTab(tabId);
    const search = useElasticsearchStore.getState().states[tabId]?.indexSearch || "";
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], loadingIndices: true } } }));
    try {
      const resp = (await ElasticsearchListIndices({
        assetId,
        search,
        page: 0,
        pageSize: 200,
      } as unknown as elasticsearch_svc.ListIndicesRequest)) as ElasticsearchIndexListResponse;
      set((s) => ({
        states: {
          ...s.states,
          [tabId]: {
            ...s.states[tabId],
            indices: resp.indices || [],
            indicesTotal: resp.total || (resp.indices || []).length,
            loadingIndices: false,
            error: null,
          },
        },
      }));
    } catch (err) {
      set((s) => ({
        states: { ...s.states, [tabId]: { ...s.states[tabId], loadingIndices: false, error: String(err) } },
      }));
    }
  },

  searchDocuments: async (tabId) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return;
    get().ensureTab(tabId);
    const search = get().states[tabId].search;
    if (!search.index) return;
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], loadingSearch: true } } }));
    try {
      let queryBody: unknown = undefined;
      if (search.query.trim()) {
        try {
          queryBody = JSON.parse(search.query);
        } catch {
          // wrap raw query into match_all bool if not JSON
          queryBody = { query: { query_string: { query: search.query } } };
        }
      }
      const req: elasticsearch_svc.SearchDocumentsRequest = {
        assetId,
        index: search.index,
        from: search.from,
        size: search.size,
      };
      if (queryBody !== undefined) req.query = JSON.stringify(queryBody);
      const resp = (await ElasticsearchSearchDocuments(req)) as ElasticsearchSearchResponse;
      set((s) => ({
        states: {
          ...s.states,
          [tabId]: { ...s.states[tabId], search: { ...search, response: resp }, loadingSearch: false },
        },
      }));
    } catch (err) {
      set((s) => ({
        states: { ...s.states, [tabId]: { ...s.states[tabId], loadingSearch: false, error: String(err) } },
      }));
    }
  },

  indexDocument: async (tabId) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return null;
    get().ensureTab(tabId);
    const doc = get().states[tabId].indexDocument;
    if (!doc.index || !doc.body.trim()) return null;
    try {
      const body = JSON.parse(doc.body);
      const req: elasticsearch_svc.IndexDocumentRequest = {
        assetId,
        index: doc.index,
        doc: body,
      };
      if (doc.id) req.id = doc.id;
      const resp = (await ElasticsearchIndexDocument(req)) as elasticsearch_svc.IndexDocumentResponse;
      await get().loadIndices(tabId);
      return { index: resp.index, id: resp.id, result: resp.result };
    } catch (err) {
      set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], error: String(err) } } }));
      return null;
    }
  },

  createIndex: async (tabId) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return null;
    get().ensureTab(tabId);
    const ci = get().states[tabId].createIndex;
    if (!ci.name) return null;
    try {
      const req: elasticsearch_svc.CreateIndexRequest = {
        assetId,
        name: ci.name,
        shards: ci.shards,
        replicas: ci.replicas,
      };
      const resp = (await ElasticsearchCreateIndex(req)) as elasticsearch_svc.IndexOperationResponse;
      set((s) => ({
        states: {
          ...s.states,
          [tabId]: { ...s.states[tabId], createIndex: defaultCreateIndex() },
        },
      }));
      await get().loadIndices(tabId);
      return resp;
    } catch (err) {
      set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], error: String(err) } } }));
      return null;
    }
  },

  deleteIndex: async (tabId, index) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return;
    try {
      await ElasticsearchDeleteIndex(assetId, index);
      await get().loadIndices(tabId);
    } catch (err) {
      set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], error: String(err) } } }));
    }
  },

  loadNodes: async (tabId) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return;
    get().ensureTab(tabId);
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], loadingNodes: true } } }));
    try {
      const resp = (await ElasticsearchListNodes(assetId)) as { nodes: ElasticsearchNode[] };
      set((s) => ({
        states: {
          ...s.states,
          [tabId]: { ...s.states[tabId], nodes: resp.nodes || [], loadingNodes: false, error: null },
        },
      }));
    } catch (err) {
      set((s) => ({
        states: { ...s.states, [tabId]: { ...s.states[tabId], loadingNodes: false, error: String(err) } },
      }));
    }
  },

  loadAliases: async (tabId) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return;
    get().ensureTab(tabId);
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], loadingAliases: true } } }));
    try {
      const resp = (await ElasticsearchListAliases(assetId)) as { aliases: ElasticsearchAlias[] };
      set((s) => ({
        states: {
          ...s.states,
          [tabId]: { ...s.states[tabId], aliases: resp.aliases || [], loadingAliases: false, error: null },
        },
      }));
    } catch (err) {
      set((s) => ({
        states: { ...s.states, [tabId]: { ...s.states[tabId], loadingAliases: false, error: String(err) } },
      }));
    }
  },

  loadTemplates: async (tabId) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return;
    get().ensureTab(tabId);
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], loadingTemplates: true } } }));
    try {
      const resp = (await ElasticsearchListIndexTemplates(assetId)) as { templates: ElasticsearchIndexTemplate[] };
      set((s) => ({
        states: {
          ...s.states,
          [tabId]: { ...s.states[tabId], templates: resp.templates || [], loadingTemplates: false, error: null },
        },
      }));
    } catch (err) {
      set((s) => ({
        states: { ...s.states, [tabId]: { ...s.states[tabId], loadingTemplates: false, error: String(err) } },
      }));
    }
  },

  loadILM: async (tabId) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return;
    get().ensureTab(tabId);
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], loadingILM: true } } }));
    try {
      const resp = (await ElasticsearchListILMPolicies(assetId)) as { policies: ElasticsearchILMPolicy[] };
      set((s) => ({
        states: {
          ...s.states,
          [tabId]: { ...s.states[tabId], ilmPolicies: resp.policies || [], loadingILM: false, error: null },
        },
      }));
    } catch (err) {
      set((s) => ({
        states: { ...s.states, [tabId]: { ...s.states[tabId], loadingILM: false, error: String(err) } },
      }));
    }
  },

  loadSnapshotRepositories: async (tabId) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return;
    get().ensureTab(tabId);
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], loadingSnapshots: true } } }));
    try {
      const resp = (await ElasticsearchListSnapshotRepositories(assetId)) as {
        repositories: ElasticsearchSnapshotRepository[];
      };
      set((s) => ({
        states: {
          ...s.states,
          [tabId]: {
            ...s.states[tabId],
            snapshotRepositories: resp.repositories || [],
            loadingSnapshots: false,
            error: null,
          },
        },
      }));
    } catch (err) {
      set((s) => ({
        states: { ...s.states, [tabId]: { ...s.states[tabId], loadingSnapshots: false, error: String(err) } },
      }));
    }
  },

  loadTasks: async (tabId) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return;
    get().ensureTab(tabId);
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], loadingTasks: true } } }));
    try {
      const resp = (await ElasticsearchListTasks(assetId)) as { tasks: ElasticsearchTask[] };
      set((s) => ({
        states: {
          ...s.states,
          [tabId]: { ...s.states[tabId], tasks: resp.tasks || [], loadingTasks: false, error: null },
        },
      }));
    } catch (err) {
      set((s) => ({
        states: { ...s.states, [tabId]: { ...s.states[tabId], loadingTasks: false, error: String(err) } },
      }));
    }
  },

  cancelTask: async (tabId, taskId) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return;
    try {
      await ElasticsearchCancelTask({ assetId, taskId });
      await get().loadTasks(tabId);
    } catch (err) {
      set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], error: String(err) } } }));
    }
  },

  refreshIndex: async (tabId, index) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return;
    try {
      await ElasticsearchRefreshIndex({ assetId, index });
    } catch (err) {
      set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], error: String(err) } } }));
    }
  },

  flushIndex: async (tabId, index) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return;
    try {
      await ElasticsearchFlushIndex({ assetId, index });
    } catch (err) {
      set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], error: String(err) } } }));
    }
  },

  closeIndex: async (tabId, index) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return;
    try {
      await ElasticsearchCloseIndex({ assetId, index });
      await get().loadIndices(tabId);
    } catch (err) {
      set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], error: String(err) } } }));
    }
  },

  openIndex: async (tabId, index) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return;
    try {
      await ElasticsearchOpenIndex({ assetId, index });
      await get().loadIndices(tabId);
    } catch (err) {
      set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], error: String(err) } } }));
    }
  },

  bulkIndex: async (tabId, index, ops) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return null;
    try {
      const resp = (await ElasticsearchBulk({ assetId, index, ops })) as { tookMs: number; errors: boolean };
      return resp;
    } catch (err) {
      set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], error: String(err) } } }));
      return null;
    }
  },

  deleteAlias: async (tabId, index, name) => {
    const assetId = getElasticsearchAssetId(tabId);
    if (!assetId) return;
    try {
      await ElasticsearchDeleteAlias({ assetId, index, name });
      await get().loadAliases(tabId);
    } catch (err) {
      set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], error: String(err) } } }));
    }
  },
}));

registerTabCloseHook((tab) => {
  if (tab.type !== "query") return;
  const meta = tab.meta as QueryTabMeta;
  if (meta.assetType !== "elasticsearch") return;
  useElasticsearchStore.setState((s) => {
    const states = { ...s.states };
    delete states[tab.id];
    return { states };
  });
});
