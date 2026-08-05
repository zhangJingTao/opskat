package rocketmq_svc

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/apache/rocketmq-client-go/v2/admin"
	"go.uber.org/zap"

	"github.com/cago-frame/cago/pkg/logger"
	"github.com/opskat/opskat/internal/model/entity/asset_entity"
)

// ClusterOverview 通过 name server 拉取 topic 列表 + 每个 topic 的 queue 数聚合得到。
// 集群视角的 broker 数量通过每个 topic 返回的 QueueData 里的 broker name 集合推算。
func (s *Service) ClusterOverview(ctx context.Context, assetID int64) (ClusterOverview, error) {
	var overview ClusterOverview
	overview.AssetID = assetID
	err := s.withAdmin(ctx, assetID, func(ctx context.Context, a admin.Admin, _ *asset_entity.Asset, _ *asset_entity.RocketMQConfig) error {
		topicList, err := a.FetchAllTopicList(ctx)
		if err != nil {
			return fmt.Errorf("拉取 topic 列表失败: %w", err)
		}
		brokerSet := map[string]struct{}{}
		for _, topic := range topicList.TopicList {
			count, brokerNames := s.queueCountForTopic(ctx, a, topic)
			overview.PartitionCount += count
			for _, b := range brokerNames {
				brokerSet[b] = struct{}{}
			}
		}
		overview.TopicCount = len(topicList.TopicList)
		overview.BrokerCount = len(brokerSet)
		return nil
	})
	return overview, err
}

func (s *Service) ListTopics(ctx context.Context, req ListTopicsRequest) (ListTopicsResponse, error) {
	resp := ListTopicsResponse{Page: req.Page, PageSize: req.PageSize}
	if req.PageSize <= 0 {
		req.PageSize = 50
	}
	if req.Page < 1 {
		req.Page = 1
	}
	err := s.withAdmin(ctx, req.AssetID, func(ctx context.Context, a admin.Admin, _ *asset_entity.Asset, _ *asset_entity.RocketMQConfig) error {
		topicList, err := a.FetchAllTopicList(ctx)
		if err != nil {
			return fmt.Errorf("拉取 topic 列表失败: %w", err)
		}
		all := make([]TopicSummary, 0, len(topicList.TopicList))
		for _, name := range topicList.TopicList {
			count, _ := s.queueCountForTopic(ctx, a, name)
			all = append(all, TopicSummary{Name: name, QueueCount: count})
		}
		if req.Search != "" {
			filter := strings.ToLower(strings.TrimSpace(req.Search))
			filtered := all[:0]
			for _, t := range all {
				if strings.Contains(strings.ToLower(t.Name), filter) {
					filtered = append(filtered, t)
				}
			}
			all = filtered
		}
		sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })
		resp.Total = len(all)
		// 分页
		start := (req.Page - 1) * req.PageSize
		if start > resp.Total {
			start = resp.Total
		}
		end := start + req.PageSize
		if end > resp.Total {
			end = resp.Total
		}
		resp.Topics = all[start:end]
		return nil
	})
	return resp, err
}

func (s *Service) GetTopic(ctx context.Context, assetID int64, topic string) (TopicDetail, error) {
	var detail TopicDetail
	err := s.withAdmin(ctx, assetID, func(ctx context.Context, a admin.Admin, _ *asset_entity.Asset, cfg *asset_entity.RocketMQConfig) error {
		queues, err := a.FetchPublishMessageQueues(ctx, topic)
		if err != nil {
			return fmt.Errorf("查询 topic queue 失败: %w", err)
		}
		detail.Name = topic
		detail.QueueCount = len(queues)
		return nil
	})
	return detail, err
}

func (s *Service) CreateTopic(ctx context.Context, req CreateTopicRequest) (TopicOperationResponse, error) {
	if req.Topic == "" {
		return TopicOperationResponse{}, fmt.Errorf("topic 不能为空")
	}
	if req.QueueNum <= 0 {
		req.QueueNum = 4
	}
	var out TopicOperationResponse
	out.Topic = req.Topic
	err := s.withAdmin(ctx, req.AssetID, func(ctx context.Context, a admin.Admin, _ *asset_entity.Asset, cfg *asset_entity.RocketMQConfig) error {
		qNum := req.QueueNum
		if err := a.CreateTopic(ctx,
			admin.WithTopicCreate(req.Topic),
			admin.WithReadQueueNums(qNum),
			admin.WithWriteQueueNums(qNum),
		); err != nil {
			return fmt.Errorf("创建 topic 失败: %w", err)
		}
		out.Message = fmt.Sprintf("已创建 topic %s, %d 个 queue", req.Topic, req.QueueNum)
		return nil
	})
	if err != nil {
		return out, err
	}
	logger.Ctx(ctx).Info("rocketmq create topic",
		zap.Int64("assetID", req.AssetID),
		zap.String("topic", req.Topic),
		zap.Int("queueNum", req.QueueNum),
	)
	return out, nil
}

func (s *Service) DeleteTopic(ctx context.Context, assetID int64, topic string) (TopicOperationResponse, error) {
	if topic == "" {
		return TopicOperationResponse{}, fmt.Errorf("topic 不能为空")
	}
	var out TopicOperationResponse
	out.Topic = topic
	err := s.withAdmin(ctx, assetID, func(ctx context.Context, a admin.Admin, _ *asset_entity.Asset, _ *asset_entity.RocketMQConfig) error {
		if err := a.DeleteTopic(ctx, admin.WithTopicDelete(topic)); err != nil {
			return fmt.Errorf("删除 topic 失败: %w", err)
		}
		out.Message = fmt.Sprintf("已删除 topic %s", topic)
		return nil
	})
	if err != nil {
		return out, err
	}
	logger.Ctx(ctx).Info("rocketmq delete topic",
		zap.Int64("assetID", assetID),
		zap.String("topic", topic),
	)
	return out, nil
}

// queueCountForTopic 通过 ExamineTopicQueue 回填 queue 数与涉及的 broker 集合。
// 失败时返回 0 + 空 broker 集合,让 ClusterOverview 在统计噪声的同时不崩。
func (s *Service) queueCountForTopic(ctx context.Context, a admin.Admin, topic string) (int, []string) {
	queues, err := a.FetchPublishMessageQueues(ctx, topic)
	if err != nil {
		return 0, nil
	}
	brokerSet := map[string]struct{}{}
	for _, q := range queues {
		if q == nil || q.BrokerName == "" {
			continue
		}
		brokerSet[q.BrokerName] = struct{}{}
	}
	brokerNames := make([]string, 0, len(brokerSet))
	for b := range brokerSet {
		brokerNames = append(brokerNames, b)
	}
	return len(queues), brokerNames
}

// currentNamespace 暂时未在使用点引用;namespace 通过 admin.WithNamespace 在 buildRocketMQAdminOpts 处注入。
// 保留以维持 ClusterOverview 内部 helper 的命名空间对称。
func (s *Service) currentNamespace(_ context.Context) string {
	return ""
}