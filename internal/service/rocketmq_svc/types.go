package rocketmq_svc

// ClusterOverview 描述 RocketMQ 集群的整体状态:broker 数量、topic 数量、partition 总数。
// 通过 name server 的 FetchAllTopicList 聚合得到,与 Kafka 的 ClusterOverview 字段保持
// 前端可读性的最小公共子集。
type ClusterOverview struct {
	AssetID        int64 `json:"assetId"`
	BrokerCount    int   `json:"brokerCount"`
	TopicCount     int   `json:"topicCount"`
	PartitionCount int   `json:"partitionCount"`
}

type Broker struct {
	BrokerID int64  `json:"brokerId"`
	Cluster   string `json:"cluster,omitempty"`
	BrokerName string `json:"brokerName,omitempty"`
}

type ListTopicsRequest struct {
	AssetID         int64  `json:"assetId"`
	IncludeInternal bool   `json:"includeInternal,omitempty"`
	Search          string `json:"search,omitempty"`
	Page            int    `json:"page,omitempty"`
	PageSize        int    `json:"pageSize,omitempty"`
}

type ListTopicsResponse struct {
	Topics   []TopicSummary `json:"topics"`
	Total    int            `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"pageSize"`
}

type TopicSummary struct {
	Name           string `json:"name"`
	QueueCount     int    `json:"queueCount"`
	WriteQueueNums int    `json:"writeQueueNums,omitempty"`
	ReadQueueNums  int    `json:"readQueueNums,omitempty"`
	Permission     string `json:"permission,omitempty"`
	Order          bool   `json:"order,omitempty"`
}

type TopicDetail struct {
	Name           string `json:"name"`
	QueueCount     int    `json:"queueCount"`
	WriteQueueNums int    `json:"writeQueueNums,omitempty"`
	ReadQueueNums  int    `json:"readQueueNums,omitempty"`
	Permission     string `json:"permission,omitempty"`
	Order          bool   `json:"order,omitempty"`
}

type CreateTopicRequest struct {
	AssetID   int64  `json:"assetId"`
	Topic     string `json:"topic"`
	QueueNum  int    `json:"queueNum"`
	Order     bool   `json:"order,omitempty"`
	PermName  int    `json:"permName,omitempty"`
}

type TopicOperationResponse struct {
	Topic   string `json:"topic"`
	Message string `json:"message,omitempty"`
}

type BrowseMessagesRequest struct {
	AssetID  int64 `json:"assetId"`
	Topic    string `json:"topic"`
	QueueID  int32 `json:"queueId"`
	Queue    int32 `json:"queue,omitempty"` // alias for QueueID
	Offset   int64 `json:"offset"`
	Num      int   `json:"num"`
	MaxBytes int   `json:"maxBytes,omitempty"`
}

type BrowseMessagesResponse struct {
	Topic        string            `json:"topic"`
	QueueID      int32             `json:"queueId"`
	StartOffset  int64             `json:"startOffset"`
	NextOffset   int64             `json:"nextOffset"`
	HasMore      bool              `json:"hasMore"`
	MinOffset    int64             `json:"minOffset"`
	MaxOffset    int64             `json:"maxOffset"`
	Records      []RocketMQMessage `json:"records"`
}

type RocketMQMessage struct {
	QueueID    int32             `json:"queueId"`
	Offset     int64             `json:"offset"`
	MsgID      string            `json:"msgId"`
	Keys       string            `json:"keys,omitempty"`
	Tag        string            `json:"tag,omitempty"`
	BornTimestamp int64          `json:"bornTimestampMs"`
	StoreTimestamp int64          `json:"storeTimestampMs"`
	BornHost   string            `json:"bornHost,omitempty"`
	StoreHost  string            `json:"storeHost,omitempty"`
	RetryTimes int               `json:"retryTimes,omitempty"`
	Body       string            `json:"body"`
	BodyBytes  int               `json:"bodyBytes"`
	BodyTruncated bool           `json:"bodyTruncated"`
	Properties map[string]string `json:"properties,omitempty"`
}

type ProduceMessageRequest struct {
	AssetID    int64             `json:"assetId"`
	Topic      string            `json:"topic"`
	QueueID    *int32            `json:"queueId,omitempty"`
	Tag        string            `json:"tag,omitempty"`
	Keys       string            `json:"keys,omitempty"`
	Key        string            `json:"key,omitempty"`
	Body       string            `json:"body"`
	Properties map[string]string `json:"properties,omitempty"`
}

type ProduceMessageResponse struct {
	Topic     string `json:"topic"`
	QueueID   int32  `json:"queueId"`
	Offset    int64  `json:"offset"`
	MsgID     string `json:"msgId"`
}
