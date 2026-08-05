import { create } from "zustand";
import {
  RocketMQBrowseMessages,
  RocketMQClusterOverview,
  RocketMQCreateTopic,
  RocketMQDeleteTopic,
  RocketMQGetTopic,
  RocketMQListTopics,
  RocketMQListBrokers,
  RocketMQListConsumerGroups,
  RocketMQListDLQTopics,
  RocketMQProduceMessage,
} from "../../wailsjs/go/rocketmq/RocketMQ";
import { rocketmq_svc } from "../../wailsjs/go/models";
import { registerTabCloseHook, useTabStore, type QueryTabMeta } from "./tabStore";

export type RocketMQView = "overview" | "topics" | "brokers" | "consumerGroups" | "dlq";

export interface RocketMQClusterOverviewInfo {
  assetId: number;
  brokerCount: number;
  topicCount: number;
  partitionCount: number;
}

export interface RocketMQTopicSummary {
  name: string;
  queueCount: number;
  writeQueueNums?: number;
  readQueueNums?: number;
  permission?: string;
  order?: boolean;
}

export interface RocketMQTopicDetail extends RocketMQTopicSummary {
  // alias of queueCount
  queueCount: number;
}

export interface RocketMQTopicListResponse {
  topics: RocketMQTopicSummary[];
  total: number;
  page: number;
  pageSize: number;
}

export interface RocketMQMessage {
  queueId: number;
  offset: number;
  msgId: string;
  keys?: string;
  tag?: string;
  bornTimestampMs: number;
  storeTimestampMs: number;
  bornHost?: string;
  storeHost?: string;
  retryTimes?: number;
  body: string;
  bodyBytes: number;
  bodyTruncated: boolean;
  properties?: Record<string, string>;
}

export interface RocketMQBrowseMessagesResponse {
  topic: string;
  queueId: number;
  startOffset: number;
  nextOffset: number;
  hasMore: boolean;
  minOffset: number;
  maxOffset: number;
  records: RocketMQMessage[];
}

export interface RocketMQProduceState {
  topic: string;
  queueId: string;
  tag: string;
  keys: string;
  body: string;
}

export interface RocketMQBrowseState {
  topic: string;
  queueId: string;
  startOffset: string;
  num: number;
  response?: RocketMQBrowseMessagesResponse;
}

export interface RocketMQCreateTopicState {
  topic: string;
  queueNum: number;
  order: boolean;
  permName: number;
}

export interface RocketMQBrokerView {
  brokerName: string;
  topicCount: number;
  queueCount: number;
  sampleTopics?: string[];
  note?: string;
}

export interface RocketMQConsumerGroup {
  groupName: string;
  consumeEnable: boolean;
  retryMaxTimes: number;
  retryQueueNums: number;
  dlqTopic?: string;
  retryTopic?: string;
  dlqDepth: number;
  retryDepth: number;
  unsupportedProgressNote?: string;
}

export interface RocketMQDLQEntry {
  topic: string;
  ownerGroup: string;
  kind: "dlq" | "retry";
  queueCount: number;
  unsupportedLagNote?: string;
}

export interface RocketMQTabState {
  activeView: RocketMQView;
  overview?: RocketMQClusterOverviewInfo;
  topics: RocketMQTopicSummary[];
  topicsTotal: number;
  topicSearch: string;
  includeInternal: boolean;
  selectedTopic?: string;
  topicDetail?: RocketMQTopicDetail;
  browse: RocketMQBrowseState;
  produce: RocketMQProduceState;
  createTopic: RocketMQCreateTopicState;
  brokers: RocketMQBrokerView[];
  brokersNote?: string;
  consumerGroups: RocketMQConsumerGroup[];
  consumerGroupsNote?: string;
  dlqEntries: RocketMQDLQEntry[];
  dlqNote?: string;
  loadingOverview: boolean;
  loadingTopics: boolean;
  loadingTopicDetail: boolean;
  loadingBrowse: boolean;
  loadingBrokers: boolean;
  loadingConsumerGroups: boolean;
  loadingDLQ: boolean;
  error: string | null;
}

function defaultCreateTopic(): RocketMQCreateTopicState {
  return { topic: "", queueNum: 4, order: false, permName: 6 };
}

function defaultProduce(): RocketMQProduceState {
  return { topic: "", queueId: "", tag: "", keys: "", body: "" };
}

function defaultBrowse(): RocketMQBrowseState {
  return { topic: "", queueId: "0", startOffset: "0", num: 10 };
}

function defaultState(): RocketMQTabState {
  return {
    activeView: "overview",
    topics: [],
    topicsTotal: 0,
    topicSearch: "",
    includeInternal: false,
    browse: defaultBrowse(),
    produce: defaultProduce(),
    createTopic: defaultCreateTopic(),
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

interface RocketMQStoreState {
  states: Record<string, RocketMQTabState>;

  ensureTab: (tabId: string) => void;
  setActiveView: (tabId: string, view: RocketMQView) => void;

  loadOverview: (tabId: string) => Promise<void>;
  loadTopics: (tabId: string) => Promise<void>;
  loadTopicDetail: (tabId: string, topic: string) => Promise<void>;
  loadBrokers: (tabId: string) => Promise<void>;
  loadConsumerGroups: (tabId: string) => Promise<void>;
  loadDLQ: (tabId: string) => Promise<void>;

  setTopicSearch: (tabId: string, value: string) => void;
  setIncludeInternal: (tabId: string, value: boolean) => void;
  setBrowse: (tabId: string, patch: Partial<RocketMQBrowseState>) => void;
  setProduce: (tabId: string, patch: Partial<RocketMQProduceState>) => void;
  setCreateTopic: (tabId: string, patch: Partial<RocketMQCreateTopicState>) => void;

  browseMessages: (tabId: string) => Promise<void>;
  produceMessage: (tabId: string) => Promise<{ topic: string; queueId: number; offset: number; msgId: string } | null>;
  createTopic: (tabId: string) => Promise<{ topic: string; message: string } | null>;
  deleteTopic: (tabId: string, topic: string) => Promise<void>;
}

function getRocketMQAssetId(tabId: string): number | null {
  const tab = useTabStore.getState().tabs.find((t) => t.id === tabId);
  if (!tab || tab.type !== "query") return null;
  return (tab.meta as QueryTabMeta).assetId;
}

export const useRocketMQStore = create<RocketMQStoreState>((set, get) => ({
  states: {},

  ensureTab: (tabId) => {
    if (get().states[tabId]) return;
    set((s) => ({ states: { ...s.states, [tabId]: defaultState() } }));
  },

  setActiveView: (tabId, view) => {
    get().ensureTab(tabId);
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], activeView: view } } }));
  },

  setTopicSearch: (tabId, value) => {
    get().ensureTab(tabId);
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], topicSearch: value } } }));
  },

  setIncludeInternal: (tabId, value) => {
    get().ensureTab(tabId);
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], includeInternal: value } } }));
  },

  setBrowse: (tabId, patch) => {
    get().ensureTab(tabId);
    set((s) => ({
      states: {
        ...s.states,
        [tabId]: { ...s.states[tabId], browse: { ...s.states[tabId].browse, ...patch } },
      },
    }));
  },

  setProduce: (tabId, patch) => {
    get().ensureTab(tabId);
    set((s) => ({
      states: {
        ...s.states,
        [tabId]: { ...s.states[tabId], produce: { ...s.states[tabId].produce, ...patch } },
      },
    }));
  },

  setCreateTopic: (tabId, patch) => {
    get().ensureTab(tabId);
    set((s) => ({
      states: {
        ...s.states,
        [tabId]: { ...s.states[tabId], createTopic: { ...s.states[tabId].createTopic, ...patch } },
      },
    }));
  },

  loadOverview: async (tabId) => {
    const assetId = getRocketMQAssetId(tabId);
    if (!assetId) return;
    get().ensureTab(tabId);
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], loadingOverview: true } } }));
    try {
      const overview = (await RocketMQClusterOverview(assetId)) as RocketMQClusterOverviewInfo;
      set((s) => ({
        states: { ...s.states, [tabId]: { ...s.states[tabId], overview, loadingOverview: false, error: null } },
      }));
    } catch (err) {
      set((s) => ({
        states: { ...s.states, [tabId]: { ...s.states[tabId], loadingOverview: false, error: String(err) } },
      }));
    }
  },

  loadTopics: async (tabId) => {
    const assetId = getRocketMQAssetId(tabId);
    if (!assetId) return;
    get().ensureTab(tabId);
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], loadingTopics: true } } }));
    try {
      const resp = (await RocketMQListTopics({
        assetId,
        includeInternal: s_tabIncludeInternal(tabId),
        search: s_tabTopicSearch(tabId),
        page: 0,
        pageSize: 200,
      } as unknown as rocketmq_svc.ListTopicsRequest)) as RocketMQTopicListResponse;
      set((s) => ({
        states: {
          ...s.states,
          [tabId]: {
            ...s.states[tabId],
            topics: resp.topics || [],
            topicsTotal: resp.total || (resp.topics || []).length,
            loadingTopics: false,
            error: null,
          },
        },
      }));
    } catch (err) {
      set((s) => ({
        states: { ...s.states, [tabId]: { ...s.states[tabId], loadingTopics: false, error: String(err) } },
      }));
    }
  },

  loadTopicDetail: async (tabId, topic) => {
    const assetId = getRocketMQAssetId(tabId);
    if (!assetId) return;
    get().ensureTab(tabId);
    set((s) => ({
      states: {
        ...s.states,
        [tabId]: { ...s.states[tabId], selectedTopic: topic, loadingTopicDetail: true },
      },
    }));
    try {
      const detail = (await RocketMQGetTopic(assetId, topic)) as RocketMQTopicDetail;
      set((s) => ({
        states: {
          ...s.states,
          [tabId]: { ...s.states[tabId], topicDetail: detail, loadingTopicDetail: false },
        },
      }));
    } catch (err) {
      set((s) => ({
        states: {
          ...s.states,
          [tabId]: { ...s.states[tabId], loadingTopicDetail: false, error: String(err) },
        },
      }));
    }
  },

  browseMessages: async (tabId) => {
    const assetId = getRocketMQAssetId(tabId);
    if (!assetId) return;
    get().ensureTab(tabId);
    const browse = get().states[tabId].browse;
    if (!browse.topic) return;
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], loadingBrowse: true } } }));
    try {
      const resp = (await RocketMQBrowseMessages({
        assetId,
        topic: browse.topic,
        queueId: parseIntOrZero(browse.queueId),
        offset: parseIntOrZero(browse.startOffset),
        num: browse.num,
      } as unknown as rocketmq_svc.BrowseMessagesRequest)) as RocketMQBrowseMessagesResponse;
      set((s) => ({
        states: {
          ...s.states,
          [tabId]: { ...s.states[tabId], browse: { ...browse, response: resp }, loadingBrowse: false },
        },
      }));
    } catch (err) {
      set((s) => ({
        states: { ...s.states, [tabId]: { ...s.states[tabId], loadingBrowse: false, error: String(err) } },
      }));
    }
  },

  produceMessage: async (tabId) => {
    const assetId = getRocketMQAssetId(tabId);
    if (!assetId) return null;
    get().ensureTab(tabId);
    const produce = get().states[tabId].produce;
    if (!produce.topic) return null;
    try {
      const req: rocketmq_svc.ProduceMessageRequest = {
        assetId,
        topic: produce.topic,
        tag: produce.tag || undefined,
        keys: produce.keys || undefined,
        body: produce.body,
      };
      const q = parseIntOrUndefined(produce.queueId);
      if (q !== null) req.queueId = q;
      const resp = (await RocketMQProduceMessage(req)) as rocketmq_svc.ProduceMessageResponse;
      // refresh topics in case new topic was auto-created
      await get().loadTopics(tabId);
      return resp;
    } catch (err) {
      set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], error: String(err) } } }));
      return null;
    }
  },

  createTopic: async (tabId) => {
    const assetId = getRocketMQAssetId(tabId);
    if (!assetId) return null;
    get().ensureTab(tabId);
    const ct = get().states[tabId].createTopic;
    if (!ct.topic) return null;
    try {
      const req: rocketmq_svc.CreateTopicRequest = {
        assetId,
        topic: ct.topic,
        queueNum: ct.queueNum,
        order: ct.order,
        permName: ct.permName,
      };
      const resp = (await RocketMQCreateTopic(req)) as rocketmq_svc.TopicOperationResponse;
      // reset form
      set((s) => ({
        states: {
          ...s.states,
          [tabId]: { ...s.states[tabId], createTopic: defaultCreateTopic() },
        },
      }));
      await get().loadTopics(tabId);
      return resp;
    } catch (err) {
      set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], error: String(err) } } }));
      return null;
    }
  },

  deleteTopic: async (tabId, topic) => {
    const assetId = getRocketMQAssetId(tabId);
    if (!assetId) return;
    try {
      await RocketMQDeleteTopic(assetId, topic);
      await get().loadTopics(tabId);
    } catch (err) {
      set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], error: String(err) } } }));
    }
  },

  loadBrokers: async (tabId) => {
    const assetId = getRocketMQAssetId(tabId);
    if (!assetId) return;
    get().ensureTab(tabId);
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], loadingBrokers: true } } }));
    try {
      const resp = (await RocketMQListBrokers(assetId)) as { brokers: RocketMQBrokerView[]; note?: string };
      set((s) => ({
        states: {
          ...s.states,
          [tabId]: { ...s.states[tabId], brokers: resp.brokers || [], brokersNote: resp.note, loadingBrokers: false },
        },
      }));
    } catch (err) {
      set((s) => ({
        states: { ...s.states, [tabId]: { ...s.states[tabId], loadingBrokers: false, error: String(err) } },
      }));
    }
  },

  loadConsumerGroups: async (tabId) => {
    const assetId = getRocketMQAssetId(tabId);
    if (!assetId) return;
    get().ensureTab(tabId);
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], loadingConsumerGroups: true } } }));
    try {
      const resp = (await RocketMQListConsumerGroups(assetId)) as {
        groups: RocketMQConsumerGroup[];
        note?: string;
      };
      set((s) => ({
        states: {
          ...s.states,
          [tabId]: {
            ...s.states[tabId],
            consumerGroups: resp.groups || [],
            consumerGroupsNote: resp.note,
            loadingConsumerGroups: false,
          },
        },
      }));
    } catch (err) {
      set((s) => ({
        states: { ...s.states, [tabId]: { ...s.states[tabId], loadingConsumerGroups: false, error: String(err) } },
      }));
    }
  },

  loadDLQ: async (tabId) => {
    const assetId = getRocketMQAssetId(tabId);
    if (!assetId) return;
    get().ensureTab(tabId);
    set((s) => ({ states: { ...s.states, [tabId]: { ...s.states[tabId], loadingDLQ: true } } }));
    try {
      const resp = (await RocketMQListDLQTopics(assetId)) as { entries: RocketMQDLQEntry[]; note?: string };
      set((s) => ({
        states: {
          ...s.states,
          [tabId]: {
            ...s.states[tabId],
            dlqEntries: resp.entries || [],
            dlqNote: resp.note,
            loadingDLQ: false,
          },
        },
      }));
    } catch (err) {
      set((s) => ({
        states: { ...s.states, [tabId]: { ...s.states[tabId], loadingDLQ: false, error: String(err) } },
      }));
    }
  },
}));

function s_tabIncludeInternal(tabId: string): boolean {
  return useRocketMQStore.getState().states[tabId]?.includeInternal || false;
}

function s_tabTopicSearch(tabId: string): string {
  return useRocketMQStore.getState().states[tabId]?.topicSearch || "";
}

function parseIntOrZero(value: string): number {
  const n = parseInt(value, 10);
  return Number.isFinite(n) ? n : 0;
}

function parseIntOrUndefined(value: string): number | null {
  const trimmed = value.trim();
  if (!trimmed) return null;
  const n = parseInt(trimmed, 10);
  return Number.isFinite(n) ? n : null;
}

registerTabCloseHook((tab) => {
  if (tab.type !== "query") return;
  const meta = tab.meta as QueryTabMeta;
  if (meta.assetType !== "rocketmq") return;
  useRocketMQStore.setState((s) => {
    const states = { ...s.states };
    delete states[tab.id];
    return { states };
  });
});
