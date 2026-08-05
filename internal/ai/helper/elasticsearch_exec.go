package helper

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/opskat/opskat/internal/ai/cmdline"
	"github.com/opskat/opskat/internal/model/entity/asset_entity"
)

// elasticsearchCommand 与 KafkaCommand / rocketmqCommand 同形。
type elasticsearchCommand struct {
	Family string
	Verb   string
	Target string
	Flags  map[string]string
}

var elasticsearchVerbs = map[string]map[string]bool{
	"cluster":  {"overview": false},
	"index":    {"list": false, "describe": true, "create": true, "delete": true, "refresh": true},
	"document": {"search": true, "index": true},
	"alias":    {"list": false, "delete": true},
	"snapshot": {"list": false},
}

// ExecElasticsearchOnAsset 是 Elasticsearch 统一 exec 的执行入口，与 ExecKafkaOnAsset
// 同形：不做权限检查，由 handleExec 在此之前完成。
func ExecElasticsearchOnAsset(ctx context.Context, asset *asset_entity.Asset, command, _ string) (string, error) {
	c, err := resolveElasticsearchCommand(command)
	if err != nil {
		return "", err
	}
	args, err := elasticsearchFlagsToArgs(c, asset.ID)
	if err != nil {
		return "", err
	}
	handle, ok := elasticsearchFamilyHandlers[c.Family]
	if !ok {
		return "", fmt.Errorf("unknown elasticsearch resource family %q; supported: %s",
			c.Family, strings.Join(slices.Sorted(maps.Keys(elasticsearchFamilyHandlers)), ", "))
	}
	return handle(ctx, args)
}

var elasticsearchFamilyHandlers = map[string]func(context.Context, map[string]any) (string, error){
	"cluster":  HandleElasticsearchCluster,
	"index":    HandleElasticsearchIndex,
	"document": HandleElasticsearchDocument,
	"alias":    HandleElasticsearchAlias,
	"snapshot": HandleElasticsearchSnapshot,
}

// CanonicalizeElasticsearchCommand 把富命令串规范化为策略匹配用的 "<action> <resource>"。
func CanonicalizeElasticsearchCommand(_ *asset_entity.Asset, command string) (string, error) {
	c, err := resolveElasticsearchCommand(command)
	if err != nil {
		return "", err
	}
	s, err := c.policyString()
	if err != nil {
		return "", err
	}
	if fields := len(strings.Fields(s)); fields != 2 {
		return "", fmt.Errorf("elasticsearch permission command %q has %d whitespace-separated tokens, want exactly 2: it would match no policy rule at all (neither allow nor deny)", s, fields)
	}
	return s, nil
}

func resolveElasticsearchCommand(command string) (*elasticsearchCommand, error) {
	c, err := ParseElasticsearchCommand(command)
	if err != nil {
		return nil, err
	}
	if err := validateElasticsearchFlags(c); err != nil {
		return nil, err
	}
	return c, nil
}

func ParseElasticsearchCommand(s string) (*elasticsearchCommand, error) {
	parsed, err := cmdline.Parse(s)
	if err != nil {
		return nil, err
	}
	verbs, ok := elasticsearchVerbs[parsed.Verb]
	if !ok {
		return nil, fmt.Errorf("unknown elasticsearch resource family %q; supported: %s",
			parsed.Verb, strings.Join(slices.Sorted(maps.Keys(elasticsearchVerbs)), ", "))
	}
	if len(parsed.Args) == 0 {
		return nil, fmt.Errorf("missing verb for %q; supported: %s",
			parsed.Verb, strings.Join(slices.Sorted(maps.Keys(verbs)), ", "))
	}
	verb := parsed.Args[0]
	needsTarget, ok := verbs[verb]
	if !ok {
		return nil, fmt.Errorf("unknown verb %q for %q; supported: %s",
			verb, parsed.Verb, strings.Join(slices.Sorted(maps.Keys(verbs)), ", "))
	}
	if len(parsed.Args) > 2 {
		return nil, fmt.Errorf("elasticsearch commands take at most two positional arguments (<family> <verb> [target]); got %d", len(parsed.Args)+1)
	}
	c := &elasticsearchCommand{Family: parsed.Verb, Verb: verb, Flags: parsed.Flags}
	if len(parsed.Args) == 2 {
		if !needsTarget {
			return nil, fmt.Errorf("verb %q takes no target, got %q; use: %s %s", verb, parsed.Args[1], c.Family, verb)
		}
		c.Target = parsed.Args[1]
	}
	if needsTarget && c.Target == "" {
		return nil, fmt.Errorf("verb %q requires a target: %s %s <name>", verb, c.Family, verb)
	}
	if err := validateElasticsearchTarget(c.Target); err != nil {
		return nil, err
	}
	return c, nil
}

func validateElasticsearchTarget(target string) error {
	for i, r := range target {
		if unicode.IsSpace(r) {
			return fmt.Errorf("target %q cannot contain whitespace (found %q at byte %d): elasticsearch permission rules are matched as exactly two space-separated tokens \"<action> <resource>\", so a name containing whitespace cannot be authorized at all", target, r, i)
		}
	}
	return nil
}

func (c *elasticsearchCommand) policyString() (string, error) {
	switch c.Family {
	case "cluster":
		if c.Verb != "overview" {
			return "", fmt.Errorf("unsupported elasticsearch command %q", elasticsearchCommandForm("cluster", c.Verb))
		}
		return "cluster.read *", nil
	case "index":
		return elasticsearchIndexCommand(c.Verb, c.Target)
	case "document":
		return elasticsearchDocumentCommand(c.Verb, c.Target)
	case "alias":
		return elasticsearchAliasCommand(c.Verb, c.Target)
	case "snapshot":
		return elasticsearchSnapshotCommand(c.Verb, c.Target)
	default:
		return "", fmt.Errorf("unknown elasticsearch resource family %q", c.Family)
	}
}

func elasticsearchIndexCommand(operation, index string) (string, error) {
	switch operation {
	case "list":
		return "index.list *", nil
	case "describe":
		index = strings.TrimSpace(index)
		if index == "" {
			return "", fmt.Errorf("index is required for %q", elasticsearchCommandForm("index", operation))
		}
		return "index.read " + index, nil
	case "create":
		index = strings.TrimSpace(index)
		if index == "" {
			return "", fmt.Errorf("index is required for %q", elasticsearchCommandForm("index", operation))
		}
		return "index.create " + index, nil
	case "delete":
		index = strings.TrimSpace(index)
		if index == "" {
			return "", fmt.Errorf("index is required for %q", elasticsearchCommandForm("index", operation))
		}
		return "index.delete " + index, nil
	case "refresh":
		index = strings.TrimSpace(index)
		if index == "" {
			return "", fmt.Errorf("index is required for %q", elasticsearchCommandForm("index", operation))
		}
		return "index.refresh " + index, nil
	default:
		return "", fmt.Errorf("unsupported elasticsearch command %q", elasticsearchCommandForm("index", operation))
	}
}

// elasticsearchAliasCommand: `alias list` 映射到 `index.alias.read *`(全局只读),
// `alias delete <index>` 映射到 `index.alias.delete <index>`——builtin 用 * 兜底匹配
// 具体 index,无需扩展规则。target 在这里表达 index,因为 DeleteAlias 必须知道
// 索引名;alias 名走 --name flag。
func elasticsearchAliasCommand(verb, target string) (string, error) {
	switch verb {
	case "list":
		return "index.alias.read *", nil
	case "delete":
		target = strings.TrimSpace(target)
		if target == "" {
			return "", fmt.Errorf("index is required for %q", elasticsearchCommandForm("alias", verb))
		}
		return "index.alias.delete " + target, nil
	default:
		return "", fmt.Errorf("unsupported elasticsearch command %q", elasticsearchCommandForm("alias", verb))
	}
}

// elasticsearchSnapshotCommand 当前只支持 list(列出快照仓库);后续如要 create /
// delete snapshot,记得把 builtin 里 snapshot.* 的 dead rule 也补上对应 canonical。
func elasticsearchSnapshotCommand(verb, _ string) (string, error) {
	switch verb {
	case "list":
		return "snapshot.read *", nil
	default:
		return "", fmt.Errorf("unsupported elasticsearch command %q", elasticsearchCommandForm("snapshot", verb))
	}
}

func elasticsearchDocumentCommand(operation, index string) (string, error) {
	index = strings.TrimSpace(index)
	if index == "" {
		return "", fmt.Errorf("index is required for %q", elasticsearchCommandForm("document", operation))
	}
	switch operation {
	case "search":
		return "document.read " + index, nil
	case "index":
		return "document.write " + index, nil
	default:
		return "", fmt.Errorf("unsupported elasticsearch command %q", elasticsearchCommandForm("document", operation))
	}
}

var elasticsearchFlagRules = map[string]map[string]kafkaFlagSpec{
	"cluster": {"overview": {}},
	"index": {
		"list":     {optional: kafkaFlags{"search": kafkaText, "page": kafkaInt, "page-size": kafkaInt}},
		"describe": {},
		"create":   {optional: kafkaFlags{"shards": kafkaInt, "replicas": kafkaInt}},
		"delete":   {},
		"refresh":  {},
	},
	"document": {
		"search": {optional: kafkaFlags{"query": kafkaText, "from": kafkaInt, "size": kafkaInt}},
		"index":  {optional: kafkaFlags{"id": kafkaText, "doc": kafkaText}},
	},
	"alias": {
		"list":   {},
		"delete": {required: kafkaFlags{"name": kafkaText}},
	},
	"snapshot": {"list": {}},
}

func validateElasticsearchFlags(c *elasticsearchCommand) error {
	spec, ok := elasticsearchFlagRules[c.Family][c.Verb]
	if !ok {
		return fmt.Errorf("no flag rules registered for %q %q", c.Family, c.Verb)
	}
	known := make(map[string]kafkaFlagCheck, len(spec.required)+len(spec.optional))
	for name, check := range spec.required {
		known[normalizeElasticsearchFlagName(name)] = check
	}
	for name, check := range spec.optional {
		known[normalizeElasticsearchFlagName(name)] = check
	}
	var unknown []string
	provided := make(map[string]kafkaProvidedFlag, len(c.Flags))
	for name, value := range c.Flags {
		normalized := normalizeElasticsearchFlagName(name)
		if _, ok := known[normalized]; !ok {
			unknown = append(unknown, name)
			continue
		}
		if prev, dup := provided[normalized]; dup {
			names := []string{prev.name, name}
			slices.Sort(names)
			return fmt.Errorf("flags --%s and --%s are the same parameter %q; pass it once",
				names[0], names[1], normalized)
		}
		provided[normalized] = kafkaProvidedFlag{name: name, value: value}
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		return fmt.Errorf("unknown flag(s) --%s for %q %q; supported: %s",
			strings.Join(unknown, ", --"), c.Family, c.Verb, kafkaSupportedFlagList(spec))
	}
	var missing []string
	for name := range spec.required {
		if strings.TrimSpace(provided[normalizeElasticsearchFlagName(name)].value) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return fmt.Errorf("%q %q requires --%s", c.Family, c.Verb, strings.Join(missing, ", --"))
	}
	for _, normalized := range slices.Sorted(maps.Keys(provided)) {
		check := known[normalized]
		if check == nil {
			continue
		}
		flag := provided[normalized]
		if err := check(flag.value); err != nil {
			return fmt.Errorf("invalid value for --%s: %w", flag.name, err)
		}
	}
	return nil
}

func normalizeElasticsearchFlagName(name string) string {
	return strings.ReplaceAll(name, "-", "_")
}

func elasticsearchFlagsToArgs(c *elasticsearchCommand, assetID int64) (map[string]any, error) {
	args := make(map[string]any, len(c.Flags)+3)
	args["asset_id"] = assetID
	args["operation"] = c.Verb
	for name, value := range c.Flags {
		args[normalizeElasticsearchFlagName(name)] = value
	}
	if c.Target != "" {
		key, ok := elasticsearchTargetArgNames[c.Family]
		if !ok {
			return nil, fmt.Errorf("elasticsearch resource family %q has no target argument, got target %q", c.Family, c.Target)
		}
		args[key] = c.Target
	}
	return args, nil
}

var elasticsearchTargetArgNames = map[string]string{
	"index":    "index",
	"document": "index",
	"alias":    "index",
}