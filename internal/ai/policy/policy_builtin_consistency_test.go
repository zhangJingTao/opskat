package policy

import (
	"encoding/json"
	"path"
	"sort"
	"strings"
	"testing"

	"github.com/opskat/opskat/internal/ai/helper"
	"github.com/opskat/opskat/internal/ai/skills"
	"github.com/opskat/opskat/internal/model/entity/asset_entity"
	"github.com/opskat/opskat/internal/model/entity/policy"
	"github.com/opskat/opskat/internal/model/entity/policy_group_entity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 守护 Defect 3: 内置 Elasticsearch / RocketMQ policy group 里的 rule 必须与
// Canonicalize*Command 实际产出的 "<action> <resource>" 形态严格对齐。
// 否则会出现两种坏结果:
//  1. 文档 (SKILL.md) / canonicalizer 输出 "document.read <index>",但 read-only
//     group 的 AllowList 写的是 "document.search *" / "document.get *",那么授权
//     read-only 的用户在 ES 上连 search 都会被卡死——文档与策略名实分离。
//  2. operator 组的 AllowList 写 "document.update *" / "document.delete *",但
//     canonicalizer 从不输出这两个动作,这两条永远是死规则,任何时候都不会被命中。
//
// 本测试做两件事:
//   A. 加载每个 builtin 组的每条 rule,用 path.Match 在 canonicalizer 已知
//      动作集(下文 elasticsearchActions / rocketmqActions)上校验 rule 的
//      action 部分;resource 部分至少要形如 "*" / "<word>"
//   B. 解析 SKILL.md 里的每个示例,canonicalize 后断言:这条 policy 串应当:
//      - 由 read-only 组允许,或
//      - 由 operator 组允许,或
//      - 落在 dangerous-deny 拒绝名单上(写/删类操作)

func TestElasticsearchBuiltinGroups_AllRulesAreCanonical(t *testing.T) {
	known := elasticsearchActionSet(t)

	for _, builtinID := range []string{
		policy.BuiltinElasticsearchReadOnly,
		policy.BuiltinElasticsearchOperator,
		policy.BuiltinElasticsearchDangerousDeny,
	} {
		pg := policy_group_entity.FindBuiltin(builtinID)
		require.NotNilf(t, pg, "builtin group %q missing", builtinID)

		var pol asset_entity.ElasticsearchPolicy
		require.NoError(t, json.Unmarshal([]byte(pg.Policy), &pol))

		combined := append([]string{}, pol.AllowList...)
		combined = append(combined, pol.DenyList...)

		for _, rule := range combined {
			rule = strings.TrimSpace(rule)
			if rule == "" {
				continue
			}
			action, resource, ok := splitCanonicalRule(rule)
			require.Truef(t, ok, "rule %q in %q must be exactly two whitespace-separated tokens", rule, builtinID)
			assert.Truef(t, resource == "*" || isWildcardable(resource),
				"rule %q in %q: resource must be '*' or a glob-able name, got %q", rule, builtinID, resource)
			matched := false
			for _, a := range known {
				if ok, _ := matchGlob(a, action); ok {
					matched = true
					break
				}
			}
			assert.Truef(t, matched,
				"rule %q in %q: action %q never matches any canonicalizer-emitted action (%v) — dead rule",
				rule, builtinID, action, known)
		}
	}
}

func TestElasticsearchSkillExamples_AllowedOrDeniedByBuiltin(t *testing.T) {
	body, ok := skills.Get(asset_entity.AssetTypeElasticsearch)
	require.True(t, ok, "ES SKILL.md is not embedded")

	examples := extractSkillCommandSection(t, body)
	require.NotEmpty(t, examples, "no ES SKILL.md examples extracted — fix the scanner or the doc")

	readOnly := mustUnmarshalElasticsearch(t, policy.BuiltinElasticsearchReadOnly)
	operator := mustUnmarshalElasticsearch(t, policy.BuiltinElasticsearchOperator)
	dangerous := mustUnmarshalElasticsearch(t, policy.BuiltinElasticsearchDangerousDeny)

	for _, ex := range examples {
		asset := &asset_entity.Asset{ID: 1, Type: asset_entity.AssetTypeElasticsearch}
		require.NoError(t, asset.SetElasticsearchConfig(&asset_entity.ElasticsearchConfig{
			URLs: []string{"http://es:9200"},
		}))
		canonical, err := helper.CanonicalizeElasticsearchCommand(asset, ex)
		require.NoErrorf(t, err, "ES example %q must canonicalize, got error", ex)
		require.Equalf(t, 2, len(strings.Fields(canonical)),
			"canonicalized %q must be exactly two whitespace-separated tokens", canonical)

		// 命中任一 allow 即可放行;同时不命中 dangerous 的 deny 列表。
		allowed := matchAny(canonical, readOnly.AllowList) || matchAny(canonical, operator.AllowList)
		denied := matchAny(canonical, dangerous.DenyList)
		assert.Truef(t, allowed || denied,
			"ES example %q canonicalizes to %q but is allowed by no builtin group and denied by no deny group — user picking read-only will see a NeedConfirm",
			ex, canonical)
	}
}

func TestElasticsearchCanonicalizer_FailClosed(t *testing.T) {
	asset := &asset_entity.Asset{ID: 1, Type: asset_entity.AssetTypeElasticsearch}
	require.NoError(t, asset.SetElasticsearchConfig(&asset_entity.ElasticsearchConfig{URLs: []string{"http://es:9200"}}))

	bad := []string{
		"unknown overview",
		"index remove orders",      // unknown verb
		"index describe",           // missing target
		"index describe has space", // whitespace in target → splits into 3+ tokens
		"index list --bogus=1",     // unknown flag
		"document index",           // missing target
		"document search",          // missing target
	}
	for _, c := range bad {
		_, err := helper.CanonicalizeElasticsearchCommand(asset, c)
		assert.Errorf(t, err, "canonicalize(%q) must fail-closed", c)
	}
}

func TestRocketMQBuiltinGroups_AllRulesAreCanonical(t *testing.T) {
	known := rocketmqActionSet()

	for _, builtinID := range []string{
		policy.BuiltinRocketMQReadOnly,
		policy.BuiltinRocketMQOperator,
		policy.BuiltinRocketMQMessageWriteDeny,
		policy.BuiltinRocketMQDangerousDeny,
	} {
		pg := policy_group_entity.FindBuiltin(builtinID)
		require.NotNilf(t, pg, "builtin group %q missing", builtinID)

		var pol asset_entity.RocketMQPolicy
		require.NoError(t, json.Unmarshal([]byte(pg.Policy), &pol))

		combined := append([]string{}, pol.AllowList...)
		combined = append(combined, pol.DenyList...)

		for _, rule := range combined {
			rule = strings.TrimSpace(rule)
			if rule == "" {
				continue
			}
			action, resource, ok := splitCanonicalRule(rule)
			require.Truef(t, ok, "rule %q in %q must be exactly two whitespace-separated tokens", rule, builtinID)
			assert.Truef(t, resource == "*" || isWildcardable(resource),
				"rule %q in %q: resource must be '*' or a glob-able name, got %q", rule, builtinID, resource)
			matched := false
			for _, a := range known {
				if ok, _ := matchGlob(a, action); ok {
					matched = true
					break
				}
			}
			// 死规则必须 fail。SDK 2.1.2 admin 没有的写入动作(如 topic.config.write)、
			// 不存在的 canonicalizer 动词(如 builtin 里写错 action 名)立刻报错,而不是
			// 用 t.Logf 静默放过——后者会让"勾了 builtin=roketmq-readonly 还是查不到
			// 数据"的故障在生产里无声积累。
			assert.Truef(t, matched,
				"rule %q in %q: action %q never matches any canonicalizer-emitted action (%v) — dead rule; remove the rule or extend the canonicalizer with the same action",
				rule, builtinID, action, known)
		}
	}
}

func TestRocketMQSkillExamples_AllowedOrDeniedByBuiltin(t *testing.T) {
	body, ok := skills.Get(asset_entity.AssetTypeRocketMQ)
	require.True(t, ok, "RocketMQ SKILL.md is not embedded")

	examples := extractSkillCommandSection(t, body)
	require.NotEmpty(t, examples, "no RocketMQ SKILL.md examples extracted")

	readOnly := mustUnmarshalRocketMQ(t, policy.BuiltinRocketMQReadOnly)
	operator := mustUnmarshalRocketMQ(t, policy.BuiltinRocketMQOperator)
	deny := mustUnmarshalRocketMQ(t, policy.BuiltinRocketMQDangerousDeny)
	msgDeny := mustUnmarshalRocketMQ(t, policy.BuiltinRocketMQMessageWriteDeny)

	for _, ex := range examples {
		asset := &asset_entity.Asset{ID: 1, Type: asset_entity.AssetTypeRocketMQ}
		require.NoError(t, asset.SetRocketMQConfig(&asset_entity.RocketMQConfig{
			NameServers: []string{"10.0.0.1:9876"},
		}))
		canonical, err := helper.CanonicalizeRocketMQCommand(asset, ex)
		require.NoErrorf(t, err, "RocketMQ example %q must canonicalize, got error", ex)

		allowed := matchAny(canonical, readOnly.AllowList) || matchAny(canonical, operator.AllowList)
		denied := matchAny(canonical, deny.DenyList) || matchAny(canonical, msgDeny.DenyList)
		assert.Truef(t, allowed || denied,
			"RocketMQ example %q canonicalizes to %q but no builtin group covers it",
			ex, canonical)
	}
}

func TestRocketMQCanonicalizer_FailClosed(t *testing.T) {
	asset := &asset_entity.Asset{ID: 1, Type: asset_entity.AssetTypeRocketMQ}
	require.NoError(t, asset.SetRocketMQConfig(&asset_entity.RocketMQConfig{
		NameServers: []string{"10.0.0.1:9876"},
	}))

	bad := []string{
		"unknown overview",
		"topic remove orders",
		"topic describe",
		"topic describe has space",
		"topic list --bogus=1",
		"message browse",
		"message produce",
	}
	for _, c := range bad {
		_, err := helper.CanonicalizeRocketMQCommand(asset, c)
		assert.Errorf(t, err, "canonicalize(%q) must fail-closed", c)
	}
}

// ---- helpers ----

// elasticsearchActionSet 返回当前 canonicalizer 已实现、且 builtin group
// 应当覆盖的 ES 动作集合。
//
// 注意:不允许手写未来动作或服务层动作冒充 canonicalizer emitted actions——
// 任何 builtin rule 命中此集合里的 action,必须保证 CanonicalizeElasticsearchCommand
// 真能产出同样的 "<action> <resource>"。否则 policy_builtin_consistency_test 会
// 失败,但更糟糕的是"勾了 read-only 但还是搜不到数据"的故障会在生产里无声积累。
//
// 此函数通过遍历(1) SKILL.md 文档示例,(2) 与每个 verb 同形的最小合成命令,
// 拿 CanonicalizeElasticsearchCommand 跑一次,把所有产出动作 union 起来——
// 唯一能往里加新 action 的合法途径,就是先在 canonicalizer 里实现对应的 verb。
func elasticsearchActionSet(t *testing.T) []string {
	t.Helper()
	asset := &asset_entity.Asset{ID: 1, Type: asset_entity.AssetTypeElasticsearch}
	if err := asset.SetElasticsearchConfig(&asset_entity.ElasticsearchConfig{
		URLs: []string{"http://es:9200"},
	}); err != nil {
		t.Fatalf("set es config: %v", err)
	}

	candidates := []string{
		// 来自 SKILL.md 的每个示例,canonicalizer 必须能产出 "<action> <resource>"。
		"cluster overview",
		"index list",
		"index describe orders",
		"index create orders",
		"index delete orders",
		"index refresh orders",
		"document search orders",
		"document index orders",
		"alias list",
		"alias delete orders --name=orders-read",
		"snapshot list",
	}
	seen := map[string]struct{}{}
	for _, cmd := range candidates {
		canonical, err := helper.CanonicalizeElasticsearchCommand(asset, cmd)
		if err != nil {
			t.Fatalf("canonicalize %q: %v (this means SKILL.md or the synthetic coverage list drifted out of sync with the canonicalizer — fix one of them)", cmd, err)
		}
		action, _, ok := splitCanonicalRule(canonical)
		if !ok {
			t.Fatalf("canonicalize %q produced %q, not exactly two tokens", cmd, canonical)
		}
		seen[action] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for a := range seen {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

func rocketmqActionSet() []string {
	return []string{
		"cluster.read",
		"broker.read",
		"topic.list",
		"topic.read",
		"topic.create",
		"topic.delete",
		"queue.read",
		"message.read",
		"message.write",
		"consumer_group.list",
		"consumer_group.read",
	}
}

func mustUnmarshalElasticsearch(t *testing.T, builtinID string) *asset_entity.ElasticsearchPolicy {
	t.Helper()
	pg := policy_group_entity.FindBuiltin(builtinID)
	require.NotNil(t, pg)
	var p asset_entity.ElasticsearchPolicy
	require.NoError(t, json.Unmarshal([]byte(pg.Policy), &p))
	return &p
}

func mustUnmarshalRocketMQ(t *testing.T, builtinID string) *asset_entity.RocketMQPolicy {
	t.Helper()
	pg := policy_group_entity.FindBuiltin(builtinID)
	require.NotNil(t, pg)
	var p asset_entity.RocketMQPolicy
	require.NoError(t, json.Unmarshal([]byte(pg.Policy), &p))
	return &p
}

func splitCanonicalRule(rule string) (action, resource string, ok bool) {
	parts := strings.Fields(rule)
	if len(parts) != 2 {
		return "", "", false
	}
	return parts[0], parts[1], true
}

// matchAny 模拟 builtin 规则的 action glob + resource glob 匹配:
// resource 部分是 glob(支持 * / ?),action 部分使用与 path.Match 相同的语义
// (与 MatchKafkaRule / MatchRocketMQRule / MatchElasticsearchRule 一致)。
func matchAny(command string, rules []string) bool {
	ca, cr, ok := splitCanonicalRule(command)
	if !ok {
		return false
	}
	for _, r := range rules {
		ra, rr, ok := splitCanonicalRule(r)
		if !ok {
			continue
		}
		// 规则可能是 "*"(匹配任意 command)— 不允许:每条规则都应当形如
		// "<action> <resource>",但若真的写了 "*" 也算覆盖。
		if r == "*" {
			return true
		}
		// action: 规则可能是字面量也可能是 glob(如 "topic.*")。先按 glob 试,
		// 不行再按字面量比较。
		actionMatch := false
		if ok, _ := matchGlob(ca, ra); ok {
			actionMatch = true
		} else if ca == ra {
			actionMatch = true
		}
		if !actionMatch {
			continue
		}
		// resource: 同样按 glob;rr 可能是 "*" 或具体词。
		if ok, _ := matchGlob(cr, rr); ok {
			return true
		}
		if cr == rr {
			return true
		}
	}
	return false
}

// matchGlob wraps path.Match with the same semantics as MatchKafkaRule.
func matchGlob(name, pattern string) (bool, error) {
	if pattern == "*" {
		return true, nil
	}
	return path.Match(pattern, name)
}

// isWildcardable returns true if s is a valid glob pattern shape: a single
// token made of letters/digits/underscore/dot/star/question.
func isWildcardable(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '_' || r == '.' || r == '-' || r == '*' || r == '?':
		default:
			return false
		}
	}
	return true
}

// extractSkillCommandSection 复用 execimpl 的抽取规则,只取"## Command syntax"
// 一节里形如 "- `<cmd>`" 的列表项。规则在 execimpl/skill_examples_test.go
// 里有详细注释,这里只取命令行文本,不做 placeholder / 围栏块等检测——
// 那些检测已由 TestSkillDocs_DocumentedExamplesAreCanonicalizable 覆盖。
func extractSkillCommandSection(t *testing.T, body string) []string {
	t.Helper()
	var (
		examples []string
		inSec    bool
	)
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(line, "## ") {
			inSec = trimmed == "## Command syntax"
			continue
		}
		if !inSec {
			continue
		}
		// 极简抽取:- / * / 数字列表项 + 一个反引号片段。
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
			rest := strings.TrimSpace(trimmed[2:])
			if strings.HasPrefix(rest, "`") && strings.HasSuffix(rest, "`") {
				cmd := rest[1 : len(rest)-1]
				if cmd != "" && !strings.ContainsAny(cmd, "[]{}<>") {
					examples = append(examples, cmd)
				}
			}
		}
	}
	return examples
}
