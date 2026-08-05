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

// rocketmqCommand 描述一条 RocketMQ 富命令串，与 KafkaCommand 同形。
// 形态：`<family> <verb> [target] [--flags]`。
type rocketmqCommand struct {
	Family string
	Verb   string
	Target string
	Flags  map[string]string
}

var rocketmqVerbs = map[string]map[string]bool{
	"cluster":         {"overview": false},
	"broker":          {"list": false},
	"topic":           {"list": false, "describe": true, "create": true, "delete": true},
	"queue":           {"list": false},
	"message":         {"browse": true, "produce": true},
	"consumer_group":  {"list": false, "describe": true},
}

var rocketmqOperationFor = map[string]string{
	"describe": "describe",
}

// ExecRocketMQOnAsset 是 RocketMQ 统一 exec 的执行入口，与 ExecKafkaOnAsset 同形：
// 不做权限检查，由 handleExec 在此之前完成。
func ExecRocketMQOnAsset(ctx context.Context, asset *asset_entity.Asset, command, _ string) (string, error) {
	c, err := resolveRocketMQCommand(command)
	if err != nil {
		return "", err
	}
	args, err := rocketmqFlagsToArgs(c, asset.ID)
	if err != nil {
		return "", err
	}
	handle, ok := rocketmqFamilyHandlers[c.Family]
	if !ok {
		return "", fmt.Errorf("unknown rocketmq resource family %q; supported: %s",
			c.Family, strings.Join(slices.Sorted(maps.Keys(rocketmqFamilyHandlers)), ", "))
	}
	return handle(ctx, args)
}

var rocketmqFamilyHandlers = map[string]func(context.Context, map[string]any) (string, error){
	"cluster":        HandleRocketMQCluster,
	"broker":         HandleRocketMQBroker,
	"topic":          HandleRocketMQTopic,
	"queue":          HandleRocketMQQueue,
	"message":        HandleRocketMQMessage,
	"consumer_group": HandleRocketMQConsumerGroup,
}

// CanonicalizeRocketMQCommand 把富命令串规范化为策略匹配用的 "<action> <resource>"。
// 与已删除的旧 rocketmq_* 工具（无）保持兼容：RocketMQPolicy 沿用 KafkaPolicy 形态。
func CanonicalizeRocketMQCommand(_ *asset_entity.Asset, command string) (string, error) {
	c, err := resolveRocketMQCommand(command)
	if err != nil {
		return "", err
	}
	s, err := c.policyString()
	if err != nil {
		return "", err
	}
	if fields := len(strings.Fields(s)); fields != 2 {
		return "", fmt.Errorf("rocketmq permission command %q has %d whitespace-separated tokens, want exactly 2: it would match no policy rule at all (neither allow nor deny)", s, fields)
	}
	return s, nil
}

func resolveRocketMQCommand(command string) (*rocketmqCommand, error) {
	c, err := ParseRocketMQCommand(command)
	if err != nil {
		return nil, err
	}
	if err := validateRocketMQFlags(c); err != nil {
		return nil, err
	}
	return c, nil
}

func ParseRocketMQCommand(s string) (*rocketmqCommand, error) {
	parsed, err := cmdline.Parse(s)
	if err != nil {
		return nil, err
	}
	verbs, ok := rocketmqVerbs[parsed.Verb]
	if !ok {
		return nil, fmt.Errorf("unknown rocketmq resource family %q; supported: %s",
			parsed.Verb, strings.Join(slices.Sorted(maps.Keys(rocketmqVerbs)), ", "))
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
		return nil, fmt.Errorf("rocketmq commands take at most two positional arguments (<family> <verb> [target]); got %d", len(parsed.Args)+1)
	}
	c := &rocketmqCommand{Family: parsed.Verb, Verb: verb, Flags: parsed.Flags}
	if len(parsed.Args) == 2 {
		if !needsTarget {
			return nil, fmt.Errorf("verb %q takes no target, got %q; use: %s %s", verb, parsed.Args[1], c.Family, verb)
		}
		c.Target = parsed.Args[1]
	}
	if needsTarget && c.Target == "" {
		return nil, fmt.Errorf("verb %q requires a target: %s %s <name>", verb, c.Family, verb)
	}
	if err := validateRocketMQTarget(c.Target); err != nil {
		return nil, err
	}
	return c, nil
}

// validateRocketMQTarget 与 validateKafkaTarget 同形：策略串是 "<action> <resource>"
// 两段式，target 中不能含任何 Unicode 空白——否则 split 后两段规则匹配不上。
func validateRocketMQTarget(target string) error {
	for i, r := range target {
		if unicode.IsSpace(r) {
			return fmt.Errorf("target %q cannot contain whitespace (found %q at byte %d): rocketmq permission rules are matched as exactly two space-separated tokens \"<action> <resource>\", so a name containing whitespace cannot be authorized at all", target, r, i)
		}
	}
	return nil
}

func (c *rocketmqCommand) policyString() (string, error) {
	switch c.Family {
	case "cluster":
		if c.Verb != "overview" {
			return "", fmt.Errorf("unsupported rocketmq command %q", rocketmqCommandForm("cluster", c.Verb))
		}
		return "cluster.read *", nil
	case "broker":
		if c.Verb != "list" {
			return "", fmt.Errorf("unsupported rocketmq command %q", rocketmqCommandForm("broker", c.Verb))
		}
		return "broker.read *", nil
	case "queue":
		if c.Verb != "list" {
			return "", fmt.Errorf("unsupported rocketmq command %q", rocketmqCommandForm("queue", c.Verb))
		}
		return "queue.read *", nil
	case "topic":
		return rocketmqTopicCommand(c.Verb, c.Target)
	case "message":
		return rocketmqMessageCommand(c.Verb, c.Target)
	case "consumer_group":
		return rocketmqConsumerGroupCommand(c.Verb, c.Target)
	default:
		return "", fmt.Errorf("unknown rocketmq resource family %q", c.Family)
	}
}

func rocketmqConsumerGroupCommand(verb, target string) (string, error) {
	switch verb {
	case "list":
		return "consumer_group.list *", nil
	case "describe":
		target = strings.TrimSpace(target)
		if target == "" {
			return "", fmt.Errorf("consumer group is required for %q", rocketmqCommandForm("consumer_group", verb))
		}
		return "consumer_group.read " + target, nil
	default:
		return "", fmt.Errorf("unsupported rocketmq command %q", rocketmqCommandForm("consumer_group", verb))
	}
}

func rocketmqTopicCommand(operation, topic string) (string, error) {
	switch operation {
	case "list":
		return "topic.list *", nil
	case "describe":
		topic = strings.TrimSpace(topic)
		if topic == "" {
			return "", fmt.Errorf("topic is required for %q", rocketmqCommandForm("topic", operation))
		}
		return "topic.read " + topic, nil
	case "create":
		topic = strings.TrimSpace(topic)
		if topic == "" {
			return "", fmt.Errorf("topic is required for %q", rocketmqCommandForm("topic", operation))
		}
		return "topic.create " + topic, nil
	case "delete":
		topic = strings.TrimSpace(topic)
		if topic == "" {
			return "", fmt.Errorf("topic is required for %q", rocketmqCommandForm("topic", operation))
		}
		return "topic.delete " + topic, nil
	default:
		return "", fmt.Errorf("unsupported rocketmq command %q", rocketmqCommandForm("topic", operation))
	}
}

func rocketmqMessageCommand(operation, topic string) (string, error) {
	topic = strings.TrimSpace(topic)
	if topic == "" {
		return "", fmt.Errorf("topic is required for %q", rocketmqCommandForm("message", operation))
	}
	switch operation {
	case "browse":
		return "message.read " + topic, nil
	case "produce":
		return "message.write " + topic, nil
	default:
		return "", fmt.Errorf("unsupported rocketmq command %q", rocketmqCommandForm("message", operation))
	}
}

var rocketmqFlagRules = map[string]map[string]kafkaFlagSpec{
	"cluster": {"overview": {}},
	"broker":  {"list": {}},
	"topic": {
		"list":     {optional: kafkaFlags{"include-internal": kafkaBool, "search": kafkaText, "page": kafkaInt, "page-size": kafkaInt}},
		"describe": {},
		"create":   {required: kafkaFlags{"queue-num": kafkaInt}},
		"delete":   {},
	},
	"queue": {"list": {}},
	"message": {
		"browse": {optional: kafkaFlags{"queue": kafkaInt, "offset": kafkaInt, "num": kafkaInt}},
		"produce": {optional: kafkaFlags{
			"tag":  kafkaText,
			"key":  kafkaText,
			"body": kafkaText,
		}},
	},
	"consumer_group": {
		"list":     {},
		"describe": {},
	},
}

func validateRocketMQFlags(c *rocketmqCommand) error {
	spec, ok := rocketmqFlagRules[c.Family][c.Verb]
	if !ok {
		return fmt.Errorf("no flag rules registered for %q %q", c.Family, c.Verb)
	}
	known := make(map[string]kafkaFlagCheck, len(spec.required)+len(spec.optional))
	for name, check := range spec.required {
		known[normalizeRocketMQFlagName(name)] = check
	}
	for name, check := range spec.optional {
		known[normalizeRocketMQFlagName(name)] = check
	}
	var unknown []string
	provided := make(map[string]kafkaProvidedFlag, len(c.Flags))
	for name, value := range c.Flags {
		normalized := normalizeRocketMQFlagName(name)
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
		if strings.TrimSpace(provided[normalizeRocketMQFlagName(name)].value) == "" {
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

func normalizeRocketMQFlagName(name string) string {
	return strings.ReplaceAll(name, "-", "_")
}

func rocketmqFlagsToArgs(c *rocketmqCommand, assetID int64) (map[string]any, error) {
	args := make(map[string]any, len(c.Flags)+3)
	args["asset_id"] = assetID
	args["operation"] = c.Verb
	for name, value := range c.Flags {
		args[normalizeRocketMQFlagName(name)] = value
	}
	if c.Target != "" {
		key, ok := rocketmqTargetArgNames[c.Family]
		if !ok {
			return nil, fmt.Errorf("rocketmq resource family %q has no target argument, got target %q", c.Family, c.Target)
		}
		args[key] = c.Target
	}
	return args, nil
}

var rocketmqTargetArgNames = map[string]string{
	"topic":          "topic",
	"message":        "topic",
	"consumer_group": "group",
}