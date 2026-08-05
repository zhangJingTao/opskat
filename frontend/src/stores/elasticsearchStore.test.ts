import { describe, it, expect, beforeEach } from "vitest";
import { useElasticsearchStore } from "../stores/elasticsearchStore";
import { useTabStore, type Tab } from "../stores/tabStore";

function makeQueryTab(id: string, assetId: number): Tab {
  return {
    id,
    type: "query",
    label: `ES ${assetId}`,
    meta: {
      type: "query",
      assetId,
      assetName: `ES ${assetId}`,
      assetIcon: "",
      assetType: "elasticsearch",
      subType: "elasticsearch",
      queryKind: "elasticsearch",
    } as Tab["meta"],
  };
}

beforeEach(() => {
  useTabStore.setState({ tabs: [] });
  useElasticsearchStore.setState({ states: {} });
});

describe("elasticsearchStore", () => {
  it("ensureTab creates a default state for a fresh tabId", () => {
    const store = useElasticsearchStore.getState();
    store.ensureTab("tab-a");
    const s = useElasticsearchStore.getState().states["tab-a"];
    expect(s).toBeDefined();
    expect(s?.activeView).toBe("overview");
    expect(s?.indices).toEqual([]);
    expect(s?.nodes).toEqual([]);
    expect(s?.aliases).toEqual([]);
    expect(s?.templates).toEqual([]);
    expect(s?.ilmPolicies).toEqual([]);
    expect(s?.snapshotRepositories).toEqual([]);
    expect(s?.tasks).toEqual([]);
  });

  it("ensureTab is idempotent — calling twice does not reset state", () => {
    const store = useElasticsearchStore.getState();
    store.ensureTab("tab-b");
    useElasticsearchStore.setState((s) => ({
      states: { ...s.states, "tab-b": { ...s.states["tab-b"]!, activeView: "nodes" } },
    }));
    store.ensureTab("tab-b");
    expect(useElasticsearchStore.getState().states["tab-b"]?.activeView).toBe("nodes");
  });

  it("setActiveView switches view among new types", () => {
    const store = useElasticsearchStore.getState();
    store.ensureTab("tab-c");
    const newViews = ["nodes", "aliases", "templates", "ilm", "snapshots", "tasks"] as const;
    for (const v of newViews) {
      store.setActiveView("tab-c", v);
      expect(useElasticsearchStore.getState().states["tab-c"]?.activeView).toBe(v);
    }
  });

  it("setIndexSearch persists through re-render of state", () => {
    const store = useElasticsearchStore.getState();
    store.ensureTab("tab-d");
    store.setIndexSearch("tab-d", "logs-*");
    expect(useElasticsearchStore.getState().states["tab-d"]?.indexSearch).toBe("logs-*");
  });

  it("loaders exist as bound functions on the store", () => {
    const store = useElasticsearchStore.getState();
    expect(typeof store.loadOverview).toBe("function");
    expect(typeof store.loadIndices).toBe("function");
    expect(typeof store.loadNodes).toBe("function");
    expect(typeof store.loadAliases).toBe("function");
    expect(typeof store.loadTemplates).toBe("function");
    expect(typeof store.loadILM).toBe("function");
    expect(typeof store.loadSnapshotRepositories).toBe("function");
    expect(typeof store.loadTasks).toBe("function");
    expect(typeof store.cancelTask).toBe("function");
    expect(typeof store.refreshIndex).toBe("function");
    expect(typeof store.flushIndex).toBe("function");
    expect(typeof store.closeIndex).toBe("function");
    expect(typeof store.openIndex).toBe("function");
    expect(typeof store.bulkIndex).toBe("function");
    expect(typeof store.deleteAlias).toBe("function");
  });

  it("loadOverview no-ops when no query tab with elasticsearch assetId exists", async () => {
    const store = useElasticsearchStore.getState();
    await store.loadOverview("tab-no-asset");
    expect(useElasticsearchStore.getState().states["tab-no-asset"]).toBeUndefined();
  });

  it("query tab with elasticsearch assetId resolves through loadOverview", async () => {
    useTabStore.setState({ tabs: [makeQueryTab("tab-q1", 42)] });
    const store = useElasticsearchStore.getState();
    // Will silently resolve under the test Wails mock; the contract we lock is that
    // ensureTab ran (state exists) and the loading flag reset.
    await store.loadOverview("tab-q1");
    const s = useElasticsearchStore.getState().states["tab-q1"];
    expect(s).toBeDefined();
    expect(s?.loadingOverview).toBe(false);
  });
});
