package policy

import (
	"context"

	"github.com/opskat/opskat/internal/ai/aictx"
	"github.com/opskat/opskat/internal/model/entity/asset_entity"
)

// MatchRocketMQRule 复用 Kafka 的两段式匹配：RocketMQPolicy = KafkaPolicy，规则形态
// 同样是 "<action> <resource>"，如 "topic.read orders" / "message.write orders"。
//
// 不重写一份：kafka_policy.go 的实现就是字符串切 2 token + path.Match，且 RocketMQ
// 的内置 deny 规则就是按这个形态写的（policy_group_entity 里 RocketMQDangerousDeny
// 的 deny 列表）。如果这里写第三份 matcher，三个内置 group 的 deny 列表在某一侧会
// 匹配不上另一侧的规则——fail-open。
func MatchRocketMQRule(rule, command string) bool {
	return MatchKafkaRule(rule, command)
}

func CheckRocketMQPolicy(ctx context.Context, p *asset_entity.RocketMQPolicy, command string) aictx.CheckResult {
	merged := EffectiveRocketMQPolicy(ctx, p)
	return checkKafkaPolicyRules(ctx, merged, command)
}