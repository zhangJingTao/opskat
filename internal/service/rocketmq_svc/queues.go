package rocketmq_svc

import (
	"context"
	"fmt"
	"sort"

	"github.com/apache/rocketmq-client-go/v2/admin"

	"github.com/opskat/opskat/internal/model/entity/asset_entity"
)

// QueueView 描述一个 message queue: 隶属的 topic + 在该 topic 内的 queueId +
// 派生的 brokerName。SDK v2.1.2 admin 不暴露 queue 深度与 offset,所以这里
// 只给定位信息,绝不假装估算 lag / 消息数。
type QueueView struct {
	Topic      string `json:"topic"`
	BrokerName string `json:"brokerName"`
	QueueID    int    `json:"queueId"`
}

type ListQueuesResponse struct {
	Queues []QueueView `json:"queues"`
	Note   string      `json:"note,omitempty"`
}

// ListQueues 遍历所有 topic 的 publish message queues,返回 topic / brokerName
// / queueId 视图。SDK 不暴露 queue 深度 / offset / broker IP / role,所以不
// 试图给出那些字段——统一把"推导不出的"放进 Note,而不是伪装。
func (s *Service) ListQueues(ctx context.Context, assetID int64) (ListQueuesResponse, error) {
	var resp ListQueuesResponse
	err := s.withAdmin(ctx, assetID, func(ctx context.Context, a admin.Admin, _ *asset_entity.Asset, _ *asset_entity.RocketMQConfig) error {
		topicList, err := a.FetchAllTopicList(ctx)
		if err != nil {
			return fmt.Errorf("拉取 topic 列表失败: %w", err)
		}
		queues := make([]QueueView, 0, 64)
		for _, topic := range topicList.TopicList {
			queueList, qerr := a.FetchPublishMessageQueues(ctx, topic)
			if qerr != nil {
				continue
			}
			for _, q := range queueList {
				if q == nil || q.BrokerName == "" {
					continue
				}
				queues = append(queues, QueueView{
					Topic:      topic,
					BrokerName: q.BrokerName,
					QueueID:    q.QueueId,
				})
			}
		}
		sort.Slice(queues, func(i, j int) bool {
			if queues[i].Topic != queues[j].Topic {
				return queues[i].Topic < queues[j].Topic
			}
			if queues[i].BrokerName != queues[j].BrokerName {
				return queues[i].BrokerName < queues[j].BrokerName
			}
			return queues[i].QueueID < queues[j].QueueID
		})
		resp.Queues = queues
		resp.Note = "SDK v2.1.2 admin 不暴露 queue 深度 / offset / broker IP / role;本视图仅含 topic→broker→queueId 定位信息"
		return nil
	})
	return resp, err
}

// ErrConsumerGroupNotFound 在 DescribeConsumerGroup 没有匹配时返回,供 AI
// helper 区分"连接失败"和"组不存在",不允许把"找不到"含糊成"无数据"。
var ErrConsumerGroupNotFound = fmt.Errorf("consumer group not found")
