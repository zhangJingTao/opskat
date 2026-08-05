package rocketmq_svc

import (
	"context"
	"fmt"
	"strings"

	"github.com/apache/rocketmq-client-go/v2/admin"

	"github.com/opskat/opskat/internal/model/entity/asset_entity"
)

// ConsumerGroup 描述 RocketMQ 消费组及其 DLQ / 重试配置。
//
// RocketMQ SDK v2.1.2 admin 没有提供按 group 维度拉取消费进度的接口
// (consumeOffset / messageAccumulate),所以这里只暴露订阅组元数据 + 派生的
// DLQ / 重试 topic。运维需要进度信息时,应到 RocketMQ console 查或升级 SDK。
type ConsumerGroup struct {
	GroupName              string `json:"groupName"`
	ConsumeEnable          bool   `json:"consumeEnable"`
	RetryMaxTimes          int    `json:"retryMaxTimes"`
	RetryQueueNums         int    `json:"retryQueueNums"`
	DLQTopic               string `json:"dlqTopic,omitempty"`
	RetryTopic             string `json:"retryTopic,omitempty"`
	DLQDepth               int    `json:"dlqDepth,omitempty"`
	RetryDepth             int    `json:"retryDepth,omitempty"`
	UnsupportedProgressNote string `json:"unsupportedProgressNote,omitempty"`
}

type ListConsumerGroupsResponse struct {
	Groups []ConsumerGroup `json:"groups"`
	SourceBroker          string `json:"sourceBroker"`
	// Note: SDK v2.1.2 admin 只支持按 brokerAddr 拉取订阅组,因此 SourceBroker 是这次
	// 拉取落地的 broker。完整订阅组集合需要逐 broker 拉取后合并;生产环境多 broker
	// 时本接口返回的是单 broker 视图。
	Note string `json:"note,omitempty"`
}

// ListConsumerGroups 通过 name server 找到任意一个 broker,再调 admin.GetAllSubscriptionGroup
// 拉订阅组配置;DLQ / 重试 topic 通过 topic 列表按命名约定 (`%DLQ%<group>` /
// `%RETRY%<group>`) 派生。
func (s *Service) ListConsumerGroups(ctx context.Context, assetID int64) (ListConsumerGroupsResponse, error) {
	var resp ListConsumerGroupsResponse
	err := s.withAdmin(ctx, assetID, func(ctx context.Context, a admin.Admin, _ *asset_entity.Asset, _ *asset_entity.RocketMQConfig) error {
		topicList, err := a.FetchAllTopicList(ctx)
		if err != nil {
			return fmt.Errorf("拉取 topic 列表失败: %w", err)
		}
		if topicList == nil || topicList.BrokerAddr == "" {
			return fmt.Errorf("name server 未返回 broker 地址,无法拉订阅组")
		}
		resp.SourceBroker = topicList.BrokerAddr
		wrapper, err := a.GetAllSubscriptionGroup(ctx, topicList.BrokerAddr, 5000)
		if err != nil {
			return fmt.Errorf("拉订阅组失败: %w", err)
		}
		dlqTopics := map[string]string{}   // groupName -> topic
		retryTopics := map[string]string{} // groupName -> topic
		dlqDepth := map[string]int{}
		retryDepth := map[string]int{}
		for _, topic := range topicList.TopicList {
			if group, ok := matchDLQTopic(topic); ok {
				dlqTopics[group] = topic
				if d, derr := s.queueDepthForTopic(ctx, a, topic); derr == nil {
					dlqDepth[group] = d
				}
				continue
			}
			if group, ok := matchRetryTopic(topic); ok {
				retryTopics[group] = topic
				if d, rerr := s.queueDepthForTopic(ctx, a, topic); rerr == nil {
					retryDepth[group] = d
				}
			}
		}
		for name, cfg := range wrapper.SubscriptionGroupTable {
			g := ConsumerGroup{
				GroupName:      name,
				ConsumeEnable:  cfg.ConsumeEnable,
				RetryMaxTimes:  cfg.RetryMaxTimes,
				RetryQueueNums: cfg.RetryQueueNums,
				DLQTopic:       dlqTopics[name],
				RetryTopic:     retryTopics[name],
				DLQDepth:       dlqDepth[name],
				RetryDepth:     retryDepth[name],
			}
			if g.DLQTopic == "" && g.RetryTopic == "" {
				g.UnsupportedProgressNote = "未发现对应 DLQ/Retry topic;消费进度信息 SDK v2.1.2 admin 未暴露"
			} else if g.DLQDepth == 0 && g.RetryDepth == 0 {
				g.UnsupportedProgressNote = "SDK v2.1.2 admin 未暴露消费组 lag/progress;DLQ/Retry 仅给出队列数"
			}
			resp.Groups = append(resp.Groups, g)
		}
		resp.Note = "RocketMQ SDK v2.1.2 admin 仅暴露订阅组元数据;消费进度需通过 RocketMQ console 或更高版本 SDK 获取"
		return nil
	})
	return resp, err
}

// matchDLQTopic 匹配 RocketMQ 默认 DLQ topic 命名:`%DLQ%<groupName>`。
// 早期版本也有 `%DLQ%Group<groupName>`,但 v5 client 写前者。
func matchDLQTopic(topic string) (string, bool) {
	const prefix = "%DLQ%"
	if !strings.HasPrefix(topic, prefix) {
		return "", false
	}
	group := strings.TrimPrefix(topic, prefix)
	if group == "" {
		return "", false
	}
	return group, true
}

// matchRetryTopic 匹配 RocketMQ 重试队列命名:`%RETRY%<groupName>`。
func matchRetryTopic(topic string) (string, bool) {
	const prefix = "%RETRY%"
	if !strings.HasPrefix(topic, prefix) {
		return "", false
	}
	group := strings.TrimPrefix(topic, prefix)
	if group == "" {
		return "", false
	}
	return group, true
}

// queueDepthForTopic 通过 FetchPublishMessageQueues 取得一个 topic 的 queue 数;
// SDK v2.1.2 admin 不暴露 maxOffset - minOffset,所以这里只给 queue 数,不假装
// 估算 lag。该函数同时被 queueCountForTopic / DLQ 复用。
func (s *Service) queueDepthForTopic(ctx context.Context, a admin.Admin, topic string) (int, error) {
	queues, err := a.FetchPublishMessageQueues(ctx, topic)
	if err != nil {
		return 0, err
	}
	return len(queues), nil
}

// DescribeConsumerGroup 取单条 group 的元数据(订阅信息 + DLQ/Retry 派生)。
// SDK v2.1.2 admin 只有 GetAllSubscriptionGroup,所以这里调用全量接口后
// 按 groupName 过滤;找不到时返回 ErrConsumerGroupNotFound,让 AI handler
// 区分"组不存在"和"底层失败"。
func (s *Service) DescribeConsumerGroup(ctx context.Context, assetID int64, groupName string) (ConsumerGroup, error) {
	if strings.TrimSpace(groupName) == "" {
		return ConsumerGroup{}, fmt.Errorf("consumer group name 不能为空")
	}
	list, err := s.ListConsumerGroups(ctx, assetID)
	if err != nil {
		return ConsumerGroup{}, err
	}
	for _, g := range list.Groups {
		if g.GroupName == groupName {
			return g, nil
		}
	}
	return ConsumerGroup{}, fmt.Errorf("%w: %s", ErrConsumerGroupNotFound, groupName)
}
