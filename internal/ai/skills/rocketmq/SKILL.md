---
name: rocketmq
description: "Manage RocketMQ clusters, topics, and messages via exec, using a family + verb + target command syntax."
---

# RocketMQ assets

## Command syntax

`<family> <verb> [target] [--flags]` — `family` is the resource kind, `verb` is
the operation, `target` names the topic.

Every example below is literally executable as written.

### cluster

- `cluster overview`

### broker

- `broker list`

### queue

- `queue list`

### topic

- `topic list`
- `topic list --include-internal --search=orders --page=1 --page-size=50`
- `topic describe orders`
- `topic create orders --queue-num=4`
- `topic delete orders`

### message

- `message browse orders`
- `message browse orders --queue=0 --offset=0 --num=10`
- `message produce orders --body='{"a":1}'`
- `message produce orders --tag=tagA --key=k1 --body='hello'`

### consumer_group

- `consumer_group list`
- `consumer_group describe orders-consumer`

## Flag reference

Every flag each verb accepts — anything else is rejected rather than ignored.
**Bold** flags are required: omitting one does not default it, the command is
rejected before it runs. Verbs not listed here take no flags at all.

- `topic list`: `--include-internal`, `--search`, `--page`, `--page-size`
- `topic create`: **`--queue-num`**
- `message browse`: `--queue`, `--offset`, `--num`
- `message produce`: `--tag`, `--key`, `--body`

## Resource authorization

The permission string for each command is one of:

- `cluster.read *` — cluster overview
- `broker.read *` — broker list
- `topic.read <name>` — describe
- `topic.list *` — list
- `topic.create <name>` — create
- `topic.delete <name>` — delete
- `queue.read *` — queue list
- `message.read <topic>` — browse
- `message.write <topic>` — produce
- `consumer_group.list *` — list
- `consumer_group.read <group>` — describe

## SDK limitations (v2.1.2 admin)

The RocketMQ Go SDK only exposes 5 admin methods: `CreateTopic`, `DeleteTopic`,
`GetAllSubscriptionGroup`, `FetchAllTopicList`, `FetchPublishMessageQueues`.
As a result:

- `topic.config.write`, `topic.perm.write`, `consumer_group.offset.write`,
  `consumer_group.create`, `acl.write` are **not** wired through AI exec — the
  SDK has no admin entry point to mutate them. Plan upgrades for those
  operations via the RocketMQ console or CLI, not the AI assistant.
- `broker.read`, `consumer_group.read`, `queue.read` are derived
  (topic→queue→brokerName aggregation for brokers/queues; filtering
  `GetAllSubscriptionGroup` for consumer groups). The helper doesn't fabricate
  broker IP, broker role, consumer lag, queue depth, or queue offsets — those
  fields don't exist in the SDK response.

## Defaults

New RocketMQ assets use the `builtin:rocketmq-readonly` and
`builtin:rocketmq-dangerous-deny` policy groups by default. `message.write` is
not in the default allow list — explicitly grant it via the RocketMQ operator
group when needed.

## Connection support

RocketMQ assets accept only these connection fields: `name_servers`,
`namespace`, `group_name`, `client_id`, ACL (`acl_enabled` + `access_key` +
`secret_key`/`credential_id`), and `ssh_asset_id`.

`tls`, `tls_*`, `proxy` and `proxy_chain` are **rejected** — the RocketMQ Go SDK
exposes no TLS or proxy transport option, so accepting them would report a
secured link over a plaintext connection. Route the traffic through an SSH
tunnel (`ssh_asset_id`) instead.
