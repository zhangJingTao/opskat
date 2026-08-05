package rocketmq

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/opskat/opskat/internal/app/i18n"
	"github.com/opskat/opskat/internal/model/entity/asset_entity"
	"github.com/opskat/opskat/internal/service/rocketmq_svc"
)

// testConnection 测试一份未保存的 RocketMQ 配置;经 conntest 注册表由 System.TestAssetConnection 分发。
func (r *RocketMQ) testConnection(ctx context.Context, configJSON string, plainPassword string) error {
	var cfg asset_entity.RocketMQConfig
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return fmt.Errorf("配置解析失败: %w", err)
	}
	return r.service.TestConnection(ctx, &cfg, plainPassword, 0)
}

func (r *RocketMQ) RocketMQClusterOverview(assetID int64) (rocketmq_svc.ClusterOverview, error) {
	return r.service.ClusterOverview(i18n.Ctx(r.ctx, r.lang.Lang()), assetID)
}

func (r *RocketMQ) RocketMQListTopics(req rocketmq_svc.ListTopicsRequest) (rocketmq_svc.ListTopicsResponse, error) {
	return r.service.ListTopics(i18n.Ctx(r.ctx, r.lang.Lang()), req)
}

func (r *RocketMQ) RocketMQGetTopic(assetID int64, topic string) (rocketmq_svc.TopicDetail, error) {
	return r.service.GetTopic(i18n.Ctx(r.ctx, r.lang.Lang()), assetID, topic)
}

func (r *RocketMQ) RocketMQCreateTopic(req rocketmq_svc.CreateTopicRequest) (rocketmq_svc.TopicOperationResponse, error) {
	return r.service.CreateTopic(i18n.Ctx(r.ctx, r.lang.Lang()), req)
}

func (r *RocketMQ) RocketMQDeleteTopic(assetID int64, topic string) (rocketmq_svc.TopicOperationResponse, error) {
	return r.service.DeleteTopic(i18n.Ctx(r.ctx, r.lang.Lang()), assetID, topic)
}

func (r *RocketMQ) RocketMQProduceMessage(req rocketmq_svc.ProduceMessageRequest) (rocketmq_svc.ProduceMessageResponse, error) {
	return r.service.ProduceMessage(i18n.Ctx(r.ctx, r.lang.Lang()), req)
}

func (r *RocketMQ) RocketMQBrowseMessages(req rocketmq_svc.BrowseMessagesRequest) (rocketmq_svc.BrowseMessagesResponse, error) {
	return r.service.BrowseMessages(i18n.Ctx(r.ctx, r.lang.Lang()), req)
}

func (r *RocketMQ) RocketMQListBrokers(assetID int64) (rocketmq_svc.ListBrokersResponse, error) {
	return r.service.ListBrokers(i18n.Ctx(r.ctx, r.lang.Lang()), assetID)
}

func (r *RocketMQ) RocketMQListConsumerGroups(assetID int64) (rocketmq_svc.ListConsumerGroupsResponse, error) {
	return r.service.ListConsumerGroups(i18n.Ctx(r.ctx, r.lang.Lang()), assetID)
}

func (r *RocketMQ) RocketMQListDLQTopics(assetID int64) (rocketmq_svc.ListDLQResponse, error) {
	return r.service.ListDLQTopics(i18n.Ctx(r.ctx, r.lang.Lang()), assetID)
}
