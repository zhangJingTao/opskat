package helper

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/opskat/opskat/internal/ai/aictx"
	"github.com/opskat/opskat/internal/service/rocketmq_svc"
)

// --- RocketMQ service context ---

type rocketmqServiceKeyType struct{}

// WithRocketMQService 将 RocketMQ 服务注入 context，让 AI handler 在同一次 AI Send
// 内复用 client（避免每次工具调用都重新 dial）。
//
// 与 WithKafkaService 同形：nil 直接返回原 ctx；调用方按 GetRocketMQService(ctx)
// 拿到的 svc 已是 release=no-op（绑定到 main.go 注入的单例）；缺省时按旧行为创建
// 一次性 Service 并由调用方在 release 中关闭。
func WithRocketMQService(ctx context.Context, svc *rocketmq_svc.Service) context.Context {
	if svc == nil {
		return ctx
	}
	return context.WithValue(ctx, rocketmqServiceKeyType{}, svc)
}

func getRocketMQService(ctx context.Context) *rocketmq_svc.Service {
	if svc, ok := ctx.Value(rocketmqServiceKeyType{}).(*rocketmq_svc.Service); ok {
		return svc
	}
	return nil
}

// rocketmqServiceFromCtx 优先返回 context 中已注入的服务（release 为 no-op），
// 缺省时按旧行为创建一次性 Service 并由调用方在 release 中关闭。
func rocketmqServiceFromCtx(ctx context.Context) (*rocketmq_svc.Service, func()) {
	if svc := getRocketMQService(ctx); svc != nil {
		return svc, func() {}
	}
	svc := rocketmq_svc.New(getSSHPool(ctx))
	return svc, svc.Close
}

// --- Handlers ---
//
// 这 4 个 HandleRocketMQ* 不做权限检查——检查由 handleExec 在调用执行器之前统一完成
// （internal/ai/tool/tool_handlers_unified.go），用的是 CanonicalizeRocketMQCommand
// 产出的双 token 策略串。别在这里补一次"保险起见"的检查：同一条命令被检查两次时，
// 用户若选的是一次性"允许"而非"全部允许"，第二次检查会为同一条命令再弹一次审批
// 对话框（HandleConfirm 只在 allowAll 时持久化 grant），并多写一条审计行。

func HandleRocketMQCluster(ctx context.Context, args map[string]any) (string, error) {
	assetID := aictx.ArgInt64(args, "asset_id")
	operation := NormalizeRocketMQOperation(aictx.ArgString(args, "operation"), "overview")
	if assetID == 0 {
		return "", fmt.Errorf("missing required parameter: asset_id")
	}
	svc, release := rocketmqServiceFromCtx(ctx)
	defer release()

	switch operation {
	case "overview":
		result, err := svc.ClusterOverview(ctx, assetID)
		if err != nil {
			return "", err
		}
		return marshalRocketMQResult(result)
	default:
		return "", fmt.Errorf("unsupported rocketmq command %q", rocketmqCommandForm("cluster", operation))
	}
}

func HandleRocketMQBroker(ctx context.Context, args map[string]any) (string, error) {
	assetID := aictx.ArgInt64(args, "asset_id")
	operation := NormalizeRocketMQOperation(aictx.ArgString(args, "operation"), "list")
	if assetID == 0 {
		return "", fmt.Errorf("missing required parameter: asset_id")
	}
	svc, release := rocketmqServiceFromCtx(ctx)
	defer release()

	switch operation {
	case "list":
		result, err := svc.ListBrokers(ctx, assetID)
		if err != nil {
			return "", err
		}
		return marshalRocketMQResult(result)
	default:
		return "", fmt.Errorf("unsupported rocketmq command %q", rocketmqCommandForm("broker", operation))
	}
}

func HandleRocketMQQueue(ctx context.Context, args map[string]any) (string, error) {
	assetID := aictx.ArgInt64(args, "asset_id")
	operation := NormalizeRocketMQOperation(aictx.ArgString(args, "operation"), "list")
	if assetID == 0 {
		return "", fmt.Errorf("missing required parameter: asset_id")
	}
	svc, release := rocketmqServiceFromCtx(ctx)
	defer release()

	switch operation {
	case "list":
		result, err := svc.ListQueues(ctx, assetID)
		if err != nil {
			return "", err
		}
		return marshalRocketMQResult(result)
	default:
		return "", fmt.Errorf("unsupported rocketmq command %q", rocketmqCommandForm("queue", operation))
	}
}

func HandleRocketMQTopic(ctx context.Context, args map[string]any) (string, error) {
	assetID := aictx.ArgInt64(args, "asset_id")
	operation := NormalizeRocketMQOperation(aictx.ArgString(args, "operation"), "list")
	if assetID == 0 {
		return "", fmt.Errorf("missing required parameter: asset_id")
	}
	svc, release := rocketmqServiceFromCtx(ctx)
	defer release()

	switch operation {
	case "list":
		req := rocketmq_svc.ListTopicsRequest{
			AssetID:         assetID,
			IncludeInternal: aictx.ArgBool(args, "include_internal"),
			Search:          strings.TrimSpace(aictx.ArgString(args, "search")),
			Page:            int(aictx.ArgInt64(args, "page")),
			PageSize:        int(aictx.ArgInt64(args, "page_size")),
		}
		result, err := svc.ListTopics(ctx, req)
		if err != nil {
			return "", err
		}
		return marshalRocketMQResult(result)
	case "get", "describe":
		result, err := svc.GetTopic(ctx, assetID, strings.TrimSpace(aictx.ArgString(args, "topic")))
		if err != nil {
			return "", err
		}
		return marshalRocketMQResult(result)
	case "create":
		req := rocketmq_svc.CreateTopicRequest{
			AssetID:  assetID,
			Topic:    strings.TrimSpace(aictx.ArgString(args, "topic")),
			QueueNum: int(aictx.ArgInt64(args, "queue_num")),
		}
		result, err := svc.CreateTopic(ctx, req)
		if err != nil {
			return "", err
		}
		return marshalRocketMQResult(result)
	case "delete":
		result, err := svc.DeleteTopic(ctx, assetID, strings.TrimSpace(aictx.ArgString(args, "topic")))
		if err != nil {
			return "", err
		}
		return marshalRocketMQResult(result)
	default:
		return "", fmt.Errorf("unsupported rocketmq command %q", rocketmqCommandForm("topic", operation))
	}
}

func HandleRocketMQMessage(ctx context.Context, args map[string]any) (string, error) {
	assetID := aictx.ArgInt64(args, "asset_id")
	operation := NormalizeRocketMQOperation(aictx.ArgString(args, "operation"), "browse")
	if assetID == 0 {
		return "", fmt.Errorf("missing required parameter: asset_id")
	}
	svc, release := rocketmqServiceFromCtx(ctx)
	defer release()

	switch operation {
	case "browse":
		req := rocketmq_svc.BrowseMessagesRequest{
			AssetID: assetID,
			Topic:   strings.TrimSpace(aictx.ArgString(args, "topic")),
			QueueID: int32(aictx.ArgInt64(args, "queue")),
			Offset:  aictx.ArgInt64(args, "offset"),
			Num:     int(aictx.ArgInt64(args, "num")),
		}
		result, err := svc.BrowseMessages(ctx, req)
		if err != nil {
			return "", err
		}
		return marshalRocketMQResult(result)
	case "produce":
		req := rocketmq_svc.ProduceMessageRequest{
			AssetID: assetID,
			Topic:   strings.TrimSpace(aictx.ArgString(args, "topic")),
			Tag:     strings.TrimSpace(aictx.ArgString(args, "tag")),
			Key:     strings.TrimSpace(aictx.ArgString(args, "key")),
			Body:    aictx.ArgString(args, "body"),
		}
		result, err := svc.ProduceMessage(ctx, req)
		if err != nil {
			return "", err
		}
		return marshalRocketMQResult(result)
	default:
		return "", fmt.Errorf("unsupported rocketmq command %q", rocketmqCommandForm("message", operation))
	}
}

func HandleRocketMQConsumerGroup(ctx context.Context, args map[string]any) (string, error) {
	assetID := aictx.ArgInt64(args, "asset_id")
	operation := NormalizeRocketMQOperation(aictx.ArgString(args, "operation"), "list")
	if assetID == 0 {
		return "", fmt.Errorf("missing required parameter: asset_id")
	}
	svc, release := rocketmqServiceFromCtx(ctx)
	defer release()

	switch operation {
	case "list":
		result, err := svc.ListConsumerGroups(ctx, assetID)
		if err != nil {
			return "", err
		}
		return marshalRocketMQResult(result)
	case "describe", "get":
		group := strings.TrimSpace(aictx.ArgString(args, "group"))
		if group == "" {
			return "", fmt.Errorf("missing required parameter for consumer_group describe: group")
		}
		result, err := svc.DescribeConsumerGroup(ctx, assetID, group)
		if err != nil {
			if errors.Is(err, rocketmq_svc.ErrConsumerGroupNotFound) {
				return "", fmt.Errorf("consumer group %q not found on broker (SDK 2.1.2 admin 仅暴露单 broker 订阅视图)", group)
			}
			return "", err
		}
		return marshalRocketMQResult(result)
	default:
		return "", fmt.Errorf("unsupported rocketmq command %q", rocketmqCommandForm("consumer_group", operation))
	}
}

func NormalizeRocketMQOperation(operation, fallback string) string {
	operation = strings.ToLower(strings.TrimSpace(operation))
	if operation == "" {
		return fallback
	}
	return operation
}

// marshalRocketMQResult 复用 kafka_helper.go 的 marshalKafkaResult：两者都是 map 序列化，
// 走相同的 error 含值兜底。
func marshalRocketMQResult(v any) (string, error) {
	return marshalKafkaResult(v)
}

// rocketmqCommandForm 拼接 family + operation 形式供错误信息使用。
func rocketmqCommandForm(family, operation string) string {
	return family + " " + operation
}