package elasticsearch_svc

import "encoding/json"

// ClusterOverview 集群级别状态:健康状态 + 节点数 + 索引数。
type ClusterOverview struct {
	AssetID      int64  `json:"assetId"`
	ClusterName  string `json:"clusterName"`
	ClusterUUID  string `json:"clusterUuid,omitempty"`
	Status       string `json:"status"` // green / yellow / red
	NodeCount    int    `json:"nodeCount"`
	IndexCount   int    `json:"indexCount"`
	ActiveShards int    `json:"activeShards,omitempty"`
}

type ClusterNode struct {
	NodeID          string  `json:"nodeId"`
	Name            string  `json:"name,omitempty"`
	Host            string  `json:"host,omitempty"`
	Role            string  `json:"role,omitempty"`
	HeapUsedPercent int     `json:"heapUsedPercent,omitempty"`
	DiskTotalBytes  int64   `json:"diskTotalBytes,omitempty"`
	DocsOnNode      int64   `json:"docsOnNode,omitempty"`
}

type ListIndicesRequest struct {
	AssetID  int64  `json:"assetId"`
	Search   string `json:"search,omitempty"`
	Page     int    `json:"page,omitempty"`
	PageSize int    `json:"pageSize,omitempty"`
}

type ListIndicesResponse struct {
	Indices  []IndexSummary `json:"indices"`
	Total    int            `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"pageSize"`
}

type IndexSummary struct {
	Name       string `json:"name"`
	Health     string `json:"health,omitempty"`
	Status     string `json:"status,omitempty"`
	DocCount   int64  `json:"docCount"`
	StoreSize  string `json:"storeSize,omitempty"`
	PrimaryShards   int    `json:"primaryShards,omitempty"`
	ReplicaShards   int    `json:"replicaShards,omitempty"`
	IsSystem   bool   `json:"isSystem"`
}

type IndexDetail struct {
	Name       string          `json:"name"`
	Settings   json.RawMessage `json:"settings,omitempty"`
	Mappings   json.RawMessage `json:"mappings,omitempty"`
	Aliases    []string        `json:"aliases,omitempty"`
}

type CreateIndexRequest struct {
	AssetID int64  `json:"assetId"`
	Name    string `json:"name"`
	Shards  int    `json:"shards,omitempty"`
	Replicas int   `json:"replicas,omitempty"`
}

type IndexOperationResponse struct {
	Index   string `json:"index"`
	Message string `json:"message,omitempty"`
}

type SearchDocumentsRequest struct {
	AssetID int64  `json:"assetId"`
	Index   string `json:"index"`
	Query   string `json:"query,omitempty"`
	From    int    `json:"from,omitempty"`
	Size    int    `json:"size,omitempty"`
}

type SearchDocumentsResponse struct {
	Index   string                `json:"index"`
	Total   int64                 `json:"total"`
	From    int                   `json:"from"`
	Size    int                   `json:"size"`
	Hits    []json.RawMessage     `json:"hits,omitempty"`
	Aggregations json.RawMessage  `json:"aggregations,omitempty"`
	Error   string                `json:"error,omitempty"`
}

type IndexDocumentRequest struct {
	AssetID int64             `json:"assetId"`
	Index   string            `json:"index"`
	ID      string            `json:"id,omitempty"`
	Doc     json.RawMessage   `json:"doc"`
}

type IndexDocumentResponse struct {
	Index  string `json:"index"`
	ID     string `json:"id"`
	Result string `json:"result,omitempty"`
}
