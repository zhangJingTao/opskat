package rocketmq_svc

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/apache/rocketmq-client-go/v2"
	"github.com/apache/rocketmq-client-go/v2/consumer"
	"github.com/apache/rocketmq-client-go/v2/primitive"
	"github.com/cago-frame/cago/pkg/logger"
	"go.uber.org/zap"

	"github.com/opskat/opskat/internal/connpool"
	"github.com/opskat/opskat/internal/model/entity/asset_entity"
)

// ProduceMessage 通过缓存或新建 producer 发送一条消息。
func (s *Service) ProduceMessage(ctx context.Context, req ProduceMessageRequest) (ProduceMessageResponse, error) {
	if strings.TrimSpace(req.Topic) == "" {
		return ProduceMessageResponse{}, fmt.Errorf("topic 不能为空")
	}
	if req.Body == "" {
		return ProduceMessageResponse{}, fmt.Errorf("消息体不能为空")
	}
	asset, cfg, password, err := s.lookup(ctx, req.AssetID)
	if err != nil {
		return ProduceMessageResponse{}, err
	}
	msg := primitive.NewMessage(strings.TrimSpace(req.Topic), []byte(req.Body))
	if req.Tag != "" {
		msg.WithTag(req.Tag)
	}
	if req.Keys != "" {
		var keyList []string
		for _, k := range strings.Split(req.Keys, ",") {
			k = strings.TrimSpace(k)
			if k != "" {
				keyList = append(keyList, k)
			}
		}
		if len(keyList) > 0 {
			msg.WithKeys(keyList)
		}
	}
	for k, v := range req.Properties {
		msg.WithProperty(k, v)
	}
	if req.QueueID != nil {
		msg.Queue = &primitive.MessageQueue{
			Topic:   req.Topic,
			QueueId: int(*req.QueueID),
		}
	}

	opCtx, cancel := s.opCtx(ctx, cfg)
	defer cancel()

	p, release, err := s.clients.AcquireProducer(opCtx, asset, cfg, password)
	if err != nil {
		return ProduceMessageResponse{}, fmt.Errorf("连接 RocketMQ producer 失败: %w", err)
	}
	defer release()

	result, err := p.SendSync(opCtx, msg)
	if err != nil {
		logger.Ctx(ctx).Error("rocketmq produce failed",
			zap.Int64("assetID", req.AssetID),
			zap.String("topic", req.Topic),
			zap.Error(err),
		)
		return ProduceMessageResponse{}, fmt.Errorf("发送消息失败: %w", err)
	}
	logger.Ctx(ctx).Info("rocketmq produce",
		zap.Int64("assetID", req.AssetID),
		zap.String("topic", req.Topic),
		zap.String("msgId", result.MsgID),
		zap.Int("queueId", result.MessageQueue.QueueId),
		zap.Int64("queueOffset", result.QueueOffset),
	)
	resp := ProduceMessageResponse{
		Topic:   req.Topic,
		MsgID:   result.MsgID,
	}
	if result.MessageQueue != nil {
		resp.QueueID = int32(result.MessageQueue.QueueId)
	}
	resp.Offset = result.QueueOffset
	return resp, nil
}

// BrowseMessages 通过 pull consumer 按 queue + offset 读取最多 Num 条消息。
// 单条消息的 body 默认截取前 64KB,base64 编码后回传(避免被中间层错误解码)。
func (s *Service) BrowseMessages(ctx context.Context, req BrowseMessagesRequest) (BrowseMessagesResponse, error) {
	if strings.TrimSpace(req.Topic) == "" {
		return BrowseMessagesResponse{}, fmt.Errorf("topic 不能为空")
	}
	if req.Num <= 0 {
		req.Num = 10
	}
	if req.Num > 50 {
		req.Num = 50
	}
	maxBytes := req.MaxBytes
	if maxBytes <= 0 {
		maxBytes = 64 * 1024
	}

	asset, cfg, password, err := s.lookup(ctx, req.AssetID)
	if err != nil {
		return BrowseMessagesResponse{}, err
	}
	opCtx, cancel := s.opCtx(ctx, cfg)
	defer cancel()

	pull, release, err := s.clients.AcquirePullConsumer(opCtx, asset, cfg, password)
	if err != nil {
		return BrowseMessagesResponse{}, fmt.Errorf("连接 RocketMQ pull consumer 失败: %w", err)
	}
	defer release()

	if err := pull.Subscribe(req.Topic, consumer.MessageSelector{}); err != nil {
		return BrowseMessagesResponse{}, fmt.Errorf("订阅 topic 失败: %w", err)
	}
	defer pull.Unsubscribe(req.Topic)

	queue := &primitive.MessageQueue{
		Topic:      req.Topic,
		BrokerName: "",
		QueueId:    int(req.QueueID),
	}
	pr, err := pull.PullFrom(opCtx, queue, req.Offset, int(req.Num))
	if err != nil {
		logger.Ctx(ctx).Error("rocketmq pull failed",
			zap.Int64("assetID", req.AssetID),
			zap.String("topic", req.Topic),
			zap.Error(err),
		)
		return BrowseMessagesResponse{}, fmt.Errorf("拉取消息失败: %w", err)
	}

	resp := BrowseMessagesResponse{
		Topic:       req.Topic,
		QueueID:     req.QueueID,
		StartOffset: req.Offset,
		MinOffset:   pr.MinOffset,
		MaxOffset:   pr.MaxOffset,
		NextOffset:  pr.NextBeginOffset,
		HasMore:     pr.NextBeginOffset < pr.MaxOffset,
	}
	for _, msg := range pr.GetMessageExts() {
		rec := RocketMQMessage{
			QueueID:        int32(msg.Queue.QueueId),
			Offset:         msg.QueueOffset,
			MsgID:          msg.MsgId,
			BornHost:       msg.BornHost,
			StoreHost:      msg.StoreHost,
			RetryTimes:     int(msg.ReconsumeTimes),
			BornTimestamp:  msg.BornTimestamp,
			StoreTimestamp: msg.StoreTimestamp,
		}
		rec.Tag = strings.TrimSpace(msg.GetTags())
		if k := strings.TrimSpace(msg.GetKeys()); k != "" {
			rec.Keys = k
		}
		rec.Body, rec.BodyBytes, rec.BodyTruncated = truncateBody(msg.Body, maxBytes)
		if tp := msg.GetProperties(); len(tp) > 0 {
			rec.Properties = tp
		}
		resp.Records = append(resp.Records, rec)
	}
	return resp, nil
}

func (s *Service) opCtx(ctx context.Context, cfg *asset_entity.RocketMQConfig) (context.Context, context.CancelFunc) {
	timeout := defaultRocketMQOperationTimeout
	if cfg != nil && cfg.RequestTimeoutSeconds > 0 {
		timeout = time.Duration(cfg.RequestTimeoutSeconds) * time.Second
	}
	return context.WithTimeout(ctx, timeout)
}

func truncateBody(body []byte, maxBytes int) (string, int, bool) {
	if len(body) == 0 {
		return "", 0, false
	}
	truncated := false
	if len(body) > maxBytes {
		body = body[:maxBytes]
		truncated = true
	}
	return base64.StdEncoding.EncodeToString(body), len(body), truncated
}

// 引用避免未使用警告
var (
	_ rocketmq.Producer
	_ = connpool.ResolveRocketMQPool
)
