import { describe, it, expect, beforeEach } from "vitest";
import { useRocketMQStore } from "../stores/rocketmqStore";
import { useTabStore, type Tab } from "../stores/tabStore";

function makeQueryTab(id: string, assetId: number): Tab {
  return {
    id,
    type: "query",
    label: `RMQ ${assetId}`,
    meta: {
      type: "query",
      assetId,
      assetName: `RMQ ${assetId}`,
      assetIcon: "",
      assetType: "rocketmq",
      subType: "rocketmq",
      queryKind: "rocketmq",
    } as Tab["meta"],
  };
}

beforeEach(() => {
  useTabStore.setState({ tabs: [] });
  useRocketMQStore.setState({ states: {} });
});

describe("rocketmqStore", () => {
  it("ensureTab creates a default state for a fresh tabId", () => {
    const store = useRocketMQStore.getState();
    store.ensureTab("tab-a");
    const s = useRocketMQStore.getState().states["tab-a"];
    expect(s).toBeDefined();
    expect(s?.activeView).toBe("overview");
    expect(s?.brokers).toEqual([]);
    expect(s?.consumerGroups).toEqual([]);
    expect(s?.dlqEntries).toEqual([]);
  });

  it("setActiveView can switch to brokers / consumerGroups / dlq", () => {
    const store = useRocketMQStore.getState();
    store.ensureTab("tab-b");
    for (const v of ["brokers", "consumerGroups", "dlq"] as const) {
      store.setActiveView("tab-b", v);
      expect(useRocketMQStore.getState().states["tab-b"]?.activeView).toBe(v);
    }
  });

  it("loaders exist as bound functions on the store", () => {
    const store = useRocketMQStore.getState();
    expect(typeof store.loadOverview).toBe("function");
    expect(typeof store.loadTopics).toBe("function");
    expect(typeof store.loadTopicDetail).toBe("function");
    expect(typeof store.loadBrokers).toBe("function");
    expect(typeof store.loadConsumerGroups).toBe("function");
    expect(typeof store.loadDLQ).toBe("function");
    expect(typeof store.browseMessages).toBe("function");
    expect(typeof store.produceMessage).toBe("function");
    expect(typeof store.createTopic).toBe("function");
    expect(typeof store.deleteTopic).toBe("function");
  });

  it("loadOverview no-ops when no query tab with rocketmq assetId exists", async () => {
    const store = useRocketMQStore.getState();
    await store.loadOverview("tab-no-asset");
    expect(useRocketMQStore.getState().states["tab-no-asset"]).toBeUndefined();
  });

  it("query tab with rocketmq assetId runs through loadOverview", async () => {
    useTabStore.setState({ tabs: [makeQueryTab("tab-q1", 7)] });
    const store = useRocketMQStore.getState();
    await store.loadOverview("tab-q1");
    const s = useRocketMQStore.getState().states["tab-q1"];
    expect(s).toBeDefined();
    expect(s?.loadingOverview).toBe(false);
  });
});
