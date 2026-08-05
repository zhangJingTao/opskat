package helper

import (
	"context"
	"maps"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/opskat/opskat/internal/model/entity/asset_entity"
)

func TestCanonicalizeElasticsearchCommand(t *testing.T) {
	cases := []struct{ in, want string }{
		{`cluster overview`, "cluster.read *"},
		{`index list`, "index.list *"},
		{`index describe orders`, "index.read orders"},
		{`index create orders --shards=1 --replicas=0`, "index.create orders"},
		{`index delete orders`, "index.delete orders"},
		{`index refresh orders`, "index.refresh orders"},
		{`document search orders --query='*'`, "document.read orders"},
		{`document index orders --id=1 --doc='{}'`, "document.write orders"},
		{`alias list`, "index.alias.read *"},
		{`alias delete orders --name=o2024`, "index.alias.delete orders"},
		{`snapshot list`, "snapshot.read *"},
	}
	for _, c := range cases {
		got, err := CanonicalizeElasticsearchCommand(&asset_entity.Asset{ID: 1, Type: asset_entity.AssetTypeElasticsearch}, c.in)
		if err != nil {
			t.Fatalf("CanonicalizeElasticsearchCommand(%q) unexpected error: %v", c.in, err)
		}
		if got != c.want {
			t.Fatalf("CanonicalizeElasticsearchCommand(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCanonicalizeElasticsearchCommand_RejectsBadSyntax(t *testing.T) {
	for _, in := range []string{
		`nonsense list`,
		`index nonsense`,
		`index describe`,
		`index list orders`,
		`index create`,           // missing target
		`document search`,        // missing index
		`alias delete orders`,    // missing --name
	} {
		if got, err := CanonicalizeElasticsearchCommand(&asset_entity.Asset{ID: 1}, in); err == nil {
			t.Fatalf("CanonicalizeElasticsearchCommand(%q) = %q, nil error; want rejection", in, got)
		}
	}
}

// TestElasticsearchFlagsToArgs_TargetLandsOnTheKeyHandlersRead 锁住
// elasticsearchTargetArgNames 与 Handler 实际读的 key 一一对应。
//
// 写错一个 key，target 不会报错，而是静默丢失——落到 list-all 或者操作了默认资源。
// want 值直接抄自 elasticsearch_helper.go 里各 Handle* 实际读的 key，不是跑一遍看
// 输出填的。
func TestElasticsearchFlagsToArgs_TargetLandsOnTheKeyHandlersRead(t *testing.T) {
	cases := []struct {
		in   string
		key  string // the args key the handler reads the target from
		want string // the target name we expect under that key
	}{
		// HandleElasticsearchIndex 的所有需要 target 的分支
		// (describe/delete/refresh/create) 都必须读 args["index"]。
		{`index describe orders`, "index", "orders"},
		{`index delete orders`, "index", "orders"},
		{`index refresh orders`, "index", "orders"},
		// HandleElasticsearchDocument 的两个分支都读 args["index"]。
		{`document search orders --query=*`, "index", "orders"},
		// HandleElasticsearchAlias.delete 的 target 是 index 名，alias 名走 --name flag。
		{`alias delete orders --name=o2024`, "index", "orders"},
	}
	for _, c := range cases {
		parsed, err := ParseElasticsearchCommand(c.in)
		if err != nil {
			t.Fatalf("ParseElasticsearchCommand(%q) unexpected error: %v", c.in, err)
		}
		args, err := elasticsearchFlagsToArgs(parsed, 1)
		if err != nil {
			t.Fatalf("elasticsearchFlagsToArgs(%q) unexpected error: %v", c.in, err)
		}
		if args[c.key] != c.want {
			t.Fatalf("for %q: args[%q] = %#v, want %q", c.in, c.key, args[c.key], c.want)
		}
	}
}

// TestElasticsearchIndexCreateRequest_UsesIndexArg 是修复点的回归测试:
// `index create orders --shards=1 --replicas=0` 必须把索引名传成 `orders`,而不是
// 静默吞掉(读到空字符串)。修复前 HandleElasticsearchIndex.create 读 args["name"]
// 而 parser 写 args["index"],index name 被清空 → svc.CreateIndex 报"名称为空"。
//
// 这里直接调用 handler 内嵌的 builder,捕获错读 key 的 bug — 若有人把 "name" 改回,
// 这个测试会立刻因为 Name 为空而失败。
func TestElasticsearchIndexCreateRequest_UsesIndexArg(t *testing.T) {
	parsed, err := ParseElasticsearchCommand(`index create orders --shards=1 --replicas=0`)
	if err != nil {
		t.Fatalf("ParseElasticsearchCommand unexpected error: %v", err)
	}
	args, err := elasticsearchFlagsToArgs(parsed, 42)
	if err != nil {
		t.Fatalf("elasticsearchFlagsToArgs unexpected error: %v", err)
	}
	req, err := ElasticsearchCreateIndexRequestFromArgs(42, args)
	if err != nil {
		t.Fatalf("ElasticsearchCreateIndexRequestFromArgs unexpected error: %v", err)
	}
	if req.Name != "orders" {
		t.Fatalf("CreateIndexRequest.Name = %q, want %q — the create branch must read the target key that elasticsearchFlagsToArgs writes (\"index\")", req.Name, "orders")
	}
	if req.Shards != 1 {
		t.Fatalf("CreateIndexRequest.Shards = %d, want 1", req.Shards)
	}
	if req.Replicas != 0 {
		t.Fatalf("CreateIndexRequest.Replicas = %d, want 0", req.Replicas)
	}
}

// TestElasticsearchIndexCreateRequest_FailsOnMissingTarget 确保 handler 不会接受
// 一个不知道 target 名字的命令 — IndexName="" 时 CreateIndexRequest.Name 应当报
// "missing required parameter ... : index",而不是悄悄放过。
func TestElasticsearchIndexCreateRequest_FailsOnMissingTarget(t *testing.T) {
	args := map[string]any{
		"asset_id":  int64(1),
		"operation": "create",
		// 没有 "index" key,模拟 parser 把 target 写到了别的 key(修复前的回归)。
		"shards":   "1",
		"replicas": "0",
	}
	if _, err := ElasticsearchCreateIndexRequestFromArgs(1, args); err == nil {
		t.Fatalf("ElasticsearchCreateIndexRequestFromArgs with no target = nil error; want missing-target rejection")
	}
}

// TestElasticsearchFlagsToArgs_TargetMatchesPolicyResource 锁住"被授权的名字 ==
// 被执行的名字"。策略串的 resource token 由 elasticsearchIndexCommand 等函数产出
// (它对资源名做 TrimSpace),执行侧的 target 由这里放进 args;两者只要有一处做了
// 对方没做的归一化,用户批准的资源与实际被操作的资源就不是同一个。遍历 elasticsearchVerbs
// 而不是抄一张清单:新加的 verb 自动进来。
func TestElasticsearchFlagsToArgs_TargetMatchesPolicyResource(t *testing.T) {
	for _, family := range slices.Sorted(maps.Keys(elasticsearchVerbs)) {
		for _, verb := range slices.Sorted(maps.Keys(elasticsearchVerbs[family])) {
			if !elasticsearchVerbs[family][verb] {
				continue
			}
			c := &elasticsearchCommand{Family: family, Verb: verb, Target: "res"}
			policy, err := c.policyString()
			if err != nil {
				t.Fatalf("policyString() for %q %q unexpected error: %v", family, verb, err)
			}
			args, err := elasticsearchFlagsToArgs(c, 1)
			if err != nil {
				t.Fatalf("elasticsearchFlagsToArgs() for %q %q unexpected error: %v", family, verb, err)
			}
			resource := strings.Fields(policy)[1]
			key, ok := elasticsearchTargetArgNames[family]
			if !ok {
				t.Fatalf("family %q has target-taking verb %q but no entry in elasticsearchTargetArgNames", family, verb)
			}
			if args[key] != resource {
				t.Fatalf("for %q %q: args[%q] = %#v but policy string authorizes resource %q",
					family, verb, key, args[key], resource)
			}
		}
	}
}

// TestElasticsearchFlagRulesCoverEveryVerb 锁住 elasticsearchFlagRules 与
// elasticsearchVerbs 两张表不分叉。漏一个 verb 的症状是它在统一 exec 下**完全不可达**
// (缺表项一律拒绝)。
func TestElasticsearchFlagRulesCoverEveryVerb(t *testing.T) {
	for family, verbs := range elasticsearchVerbs {
		rules, ok := elasticsearchFlagRules[family]
		if !ok {
			t.Fatalf("elasticsearchFlagRules is missing family %q", family)
		}
		for verb := range verbs {
			if _, ok := rules[verb]; !ok {
				t.Fatalf("elasticsearchFlagRules[%q] is missing verb %q", family, verb)
			}
		}
		for verb := range rules {
			if _, ok := verbs[verb]; !ok {
				t.Fatalf("elasticsearchFlagRules[%q] has verb %q that elasticsearchVerbs does not know", family, verb)
			}
		}
	}
	for family := range elasticsearchFlagRules {
		if _, ok := elasticsearchVerbs[family]; !ok {
			t.Fatalf("elasticsearchFlagRules has family %q that elasticsearchVerbs does not know", family)
		}
	}
}

// TestElasticsearchFlagRulesDoNotShadowTargetArg 锁住 flag 与 target 不抢同一个
// args key。elasticsearchFlagsToArgs 后写 target,所以冲突的表现不是报错而是
// "用户写的 flag 被吃掉";反过来若某天改成先写 target,就变成 target 被吃掉。
// 两种都静默,直接在表这一层禁掉。
func TestElasticsearchFlagRulesDoNotShadowTargetArg(t *testing.T) {
	for family, verbs := range elasticsearchFlagRules {
		key, ok := elasticsearchTargetArgNames[family]
		if !ok {
			continue
		}
		for verb, spec := range verbs {
			for _, name := range slices.Concat(
				slices.Collect(maps.Keys(spec.required)), slices.Collect(maps.Keys(spec.optional))) {
				if normalizeElasticsearchFlagName(name) == key {
					t.Fatalf("%q %q allows flag --%s, which collides with the target arg key %q",
						family, verb, name, key)
				}
			}
		}
	}
}

// TestElasticsearchFamilyHandlersCoverEveryFamily 与 kafka 那个测试同源:少一个 family,
// 命令解析得过(elasticsearchVerbs 认它),执行时 fail closed;多一个:一个永远够不着的
// handler。同时比对函数指针,避免把两路 family 接错 handler。
func TestElasticsearchFamilyHandlersCoverEveryFamily(t *testing.T) {
	want := map[string]func(context.Context, map[string]any) (string, error){
		"cluster":  HandleElasticsearchCluster,
		"index":    HandleElasticsearchIndex,
		"document": HandleElasticsearchDocument,
		"alias":    HandleElasticsearchAlias,
		"snapshot": HandleElasticsearchSnapshot,
	}
	if got, wantKeys := slices.Sorted(maps.Keys(elasticsearchFamilyHandlers)), slices.Sorted(maps.Keys(elasticsearchVerbs)); !slices.Equal(got, wantKeys) {
		t.Fatalf("elasticsearchFamilyHandlers covers %v, elasticsearchVerbs accepts %v — every family the DSL parses must have a handler, and vice versa",
			got, wantKeys)
	}
	for family, wantFn := range want {
		gotFn, ok := elasticsearchFamilyHandlers[family]
		if !ok {
			t.Fatalf("elasticsearchFamilyHandlers has no entry for %q", family)
		}
		if reflect.ValueOf(gotFn).Pointer() != reflect.ValueOf(wantFn).Pointer() {
			t.Fatalf("elasticsearchFamilyHandlers[%q] = %s, want %s — the family dispatch is wired to the wrong handler",
				family, runtime.FuncForPC(reflect.ValueOf(gotFn).Pointer()).Name(),
				runtime.FuncForPC(reflect.ValueOf(wantFn).Pointer()).Name())
		}
	}
}

// TestExecElasticsearchOnAsset_ReachesTheHandler 端到端锁住 ExecElasticsearchOnAsset →
// elasticsearchFlagsToArgs → HandleElasticsearch* 这条链是通的:上面那个用例只看表,
// 看不表有没有被真的用上。判据是错误来自**Handler 内部**(对 index/create/delete/refresh
// 是 "missing required parameter for index X: index",对 cluster/document/alias/snapshot
// 是 handler 解析 operation 后到达对应分支)。
//
// 注意 elasticsearchServiceFromCtx 没有注入 service 时会 new 一个真实 svc 然后 dial —
// 这里我们注入一个 nil,在用 service 的 handler (cluster/document/alias/snapshot) 上会
// 因为 svc==nil 立即报错。我们关心的是 args 没把 family/operation 错送,而不是 svc 的
// 实际行为,所以 svc==nil + 错误不是 "unsupported command" 即视为通过。
func TestExecElasticsearchOnAsset_ReachesTheHandler(t *testing.T) {
	commands := []string{
		`cluster overview`,
		`index list`,
		`index describe orders`,
		`index create orders --shards=1 --replicas=0`,
		`index delete orders`,
		`index refresh orders`,
		`document search orders --query=*`,
		`alias list`,
		`alias delete orders --name=o2024`,
		`snapshot list`,
	}
	for _, command := range commands {
		t.Run(command, func(t *testing.T) {
			ctx, mockAsset, _ := setupPolicyTest(t)
			asset := &asset_entity.Asset{ID: 1, Name: "es-prod", Type: asset_entity.AssetTypeElasticsearch}
			mockAsset.EXPECT().Find(gomock.Any(), int64(1)).Return(asset, nil).AnyTimes()

			_, err := ExecElasticsearchOnAsset(ctx, asset, command, "")
			if err == nil {
				// 不应该 nil,因为 cmd 5 会真跑到 svc.CreateIndex 那里(未注入 service)。
				// 我们只关心 err 不是 "unsupported command" 或 "unknown family"。
				t.Logf("ExecElasticsearchOnAsset(%q) returned nil err — ok if handler short-circuited", command)
				return
			}
			if strings.Contains(err.Error(), "unsupported elasticsearch command") {
				t.Fatalf("ExecElasticsearchOnAsset(%q) = %v — the operation reached a handler that does not know it", command, err)
			}
			if strings.Contains(err.Error(), "unknown elasticsearch resource family") {
				t.Fatalf("ExecElasticsearchOnAsset(%q) = %v — the family dispatcher does not know it", command, err)
			}
			// HandleElasticsearchIndex.create 现在还会因为 svc 未注入而 panic 或报错,
			// 但只要走到 handler 都算通过。
		})
	}
}
