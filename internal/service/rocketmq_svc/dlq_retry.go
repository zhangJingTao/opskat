package rocketmq_svc

import (
	"context"
	"fmt"
	"sort"

	"github.com/apache/rocketmq-client-go/v2/admin"

	"github.com/opskat/opskat/internal/model/entity/asset_entity"
)

// DLQEntry 描述一个 DLQ / Retry topic,以及派生的 owner group。
// 真正的"积压"信息在 SDK v2.1.2 上拿不到,这里只暴露 queue 数与可见元数据。
type DLQEntry struct {
	Topic      string `json:"topic"`
	OwnerGroup string `json:"ownerGroup"`
	Kind       string `json:"kind"` // "dlq" | "retry"
	QueueCount int    `json:"queueCount"`
	// LagBytes / LagMessages 暂未实现;SDK v2.1.2 admin 不暴露 maxOffset/minOffset。
	// 保持字段以避免未来加监控时需要改前端。
	UnsupportedLagNote string `json:"unsupportedLagNote,omitempty"`
}

type ListDLQResponse struct {
	Entries []DLQEntry `json:"entries"`
	Note    string     `json:"note,omitempty"`
}

// ListDLQTopics 通过 topic 列表 + queue 数聚合 DLQ / Retry 视图。
// 不依赖 SDK 暴露 ACL / offset —— 派生关系只来自 topic 命名约定。
func (s *Service) ListDLQTopics(ctx context.Context, assetID int64) (ListDLQResponse, error) {
	var resp ListDLQResponse
	err := s.withAdmin(ctx, assetID, func(ctx context.Context, a admin.Admin, _ *asset_entity.Asset, _ *asset_entity.RocketMQConfig) error {
		topicList, err := a.FetchAllTopicList(ctx)
		if err != nil {
			return fmt.Errorf("拉取 topic 列表失败: %w", err)
		}
		for _, topic := range topicList.TopicList {
			kind, owner, ok := classifyDLQTopic(topic)
			if !ok {
				continue
			}
			depth, derr := s.queueDepthForTopic(ctx, a, topic)
			if derr != nil {
				depth = 0
			}
			resp.Entries = append(resp.Entries, DLQEntry{
				Topic:               topic,
				OwnerGroup:          owner,
				Kind:                kind,
				QueueCount:          depth,
				UnsupportedLagNote:  "RocketMQ SDK v2.1.2 admin 不暴露消费进度 lag;queue 数仅为分区数,非消息数",
			})
		}
		sort.Slice(resp.Entries, func(i, j int) bool {
			if resp.Entries[i].Kind != resp.Entries[j].Kind {
				return resp.Entries[i].Kind < resp.Entries[j].Kind
			}
			return resp.Entries[i].Topic < resp.Entries[j].Topic
		})
		resp.Note = "DLQ/Retry 通过 topic 命名约定派生;SDK v2.1.2 admin 不暴露重投递或消费进度"
		return nil
	})
	return resp, err
}

// classifyDLQTopic 同时识别 %DLQ% / %RETRY% 前缀的 topic。
// 命中返回 (kind, ownerGroup, true);不命中返回 ("", "", false)。
func classifyDLQTopic(topic string) (string, string, bool) {
	if group, ok := matchDLQTopic(topic); ok {
		return "dlq", group, true
	}
	if group, ok := matchRetryTopic(topic); ok {
		return "retry", group, true
	}
	return "", "", false
}
