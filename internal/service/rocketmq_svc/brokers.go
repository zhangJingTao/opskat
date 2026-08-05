package rocketmq_svc

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/apache/rocketmq-client-go/v2/admin"

	"github.com/opskat/opskat/internal/model/entity/asset_entity"
)

// BrokerView 描述从 topic → queue → broker 推导出来的 broker 视图。
//
// RocketMQ SDK v2.1.2 admin 没有 GetBrokerClusterInfo / ExamineBroker 等接口:
// 不支持列出 broker 列表、broker 配置、broker 运行时统计。BrokerView 因此只能
// 通过遍历 topic 的 FetchPublishMessageQueues 推导出 brokerName 集合;
// broker 的 IP / 端口 / 角色(MASTER / SLAVE)/ 配置变更都拿不到。
type BrokerView struct {
	BrokerName  string   `json:"brokerName"`
	TopicCount  int      `json:"topicCount"`
	QueueCount  int      `json:"queueCount"`
	SampleTopics []string `json:"sampleTopics,omitempty"`
	Role        string   `json:"role,omitempty"` // 留空,SDK 不支持
	Addr        string   `json:"addr,omitempty"` // 留空,SDK 不支持
	Note        string   `json:"note,omitempty"`
}

type ListBrokersResponse struct {
	Brokers []BrokerView `json:"brokers"`
	Note    string       `json:"note,omitempty"`
}

// ListBrokers 派生出集群视角下的 broker 列表 + 每个 broker 服务的 topic 数。
// 不支持的部分(运行时统计 / IP / 配置)在 Note 里如实说明。
func (s *Service) ListBrokers(ctx context.Context, assetID int64) (ListBrokersResponse, error) {
	var resp ListBrokersResponse
	err := s.withAdmin(ctx, assetID, func(ctx context.Context, a admin.Admin, _ *asset_entity.Asset, _ *asset_entity.RocketMQConfig) error {
		topicList, err := a.FetchAllTopicList(ctx)
		if err != nil {
			return fmt.Errorf("拉取 topic 列表失败: %w", err)
		}
		brokerTopics := map[string]map[string]struct{}{}
		brokerQueues := map[string]int{}
		for _, topic := range topicList.TopicList {
			queues, qerr := a.FetchPublishMessageQueues(ctx, topic)
			if qerr != nil {
				continue
			}
			for _, q := range queues {
				if q == nil || q.BrokerName == "" {
					continue
				}
				if brokerTopics[q.BrokerName] == nil {
					brokerTopics[q.BrokerName] = map[string]struct{}{}
				}
				brokerTopics[q.BrokerName][topic] = struct{}{}
				brokerQueues[q.BrokerName]++
			}
		}
		for name, topics := range brokerTopics {
			queueCount := brokerQueues[name]
			view := BrokerView{
				BrokerName: name,
				TopicCount: len(topics),
				QueueCount: queueCount,
				Note:       "RocketMQ SDK v2.1.2 admin 不暴露 broker IP/角色/配置;视图由 topic→queue 推导",
			}
			// 最多采样 5 个 topic,避免响应过大。
			if len(topics) > 0 {
				sample := make([]string, 0, 5)
				for t := range topics {
					sample = append(sample, t)
					if len(sample) >= 5 {
						break
					}
				}
				sort.Strings(sample)
				view.SampleTopics = sample
			}
			resp.Brokers = append(resp.Brokers, view)
		}
		sort.Slice(resp.Brokers, func(i, j int) bool {
			return resp.Brokers[i].BrokerName < resp.Brokers[j].BrokerName
		})
		resp.Note = strings.Join([]string{
			"视图由 topic→queue→brokerName 推导。",
			"SDK v2.1.2 admin 不支持:列出 broker 详细配置、运行时统计、IP、角色。",
			"如需完整 broker 视图,请升级 SDK 或使用 RocketMQ console。",
		}, " ")
		return nil
	})
	return resp, err
}
