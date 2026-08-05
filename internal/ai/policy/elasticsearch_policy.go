package policy

import (
	"context"

	"github.com/opskat/opskat/internal/ai/aictx"
	"github.com/opskat/opskat/internal/model/entity/asset_entity"
)

// MatchElasticsearchRule 与 MatchRocketMQRule 一样复用 Kafka 的两段式匹配：
// ElasticsearchPolicy = KafkaPolicy（policy/policy.go:150）。三个内置 group 的
// deny 规则（policy_group_entity 里 ElasticsearchDangerousDeny）就是按这个形态写的，
// 如果走第三份 matcher，deny 列表会在某一侧匹配不上另一侧的规则——fail-open。
func MatchElasticsearchRule(rule, command string) bool {
	return MatchKafkaRule(rule, command)
}

func CheckElasticsearchPolicy(ctx context.Context, p *asset_entity.ElasticsearchPolicy, command string) aictx.CheckResult {
	merged := EffectiveElasticsearchPolicy(ctx, p)
	return checkKafkaPolicyRules(ctx, merged, command)
}