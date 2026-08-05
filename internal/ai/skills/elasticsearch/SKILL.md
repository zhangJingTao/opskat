---
name: elasticsearch
description: "Manage Elasticsearch clusters, indices, and documents via exec, using a family + verb + target command syntax."
---

# Elasticsearch assets

## Command syntax

`<family> <verb> [target] [--flags]` — `family` is the resource kind, `verb` is
the operation, `target` names the index.

Every example below is literally executable as written.

### cluster

- `cluster overview`

### index

- `index list`
- `index list --search=orders-* --page=1 --page-size=50`
- `index describe orders`
- `index create orders --shards=1 --replicas=0`
- `index delete orders`
- `index refresh orders`

### document

- `document search orders`
- `document search orders --query='status:active' --from=0 --size=20`
- `document index orders --id=42 --doc='{"name":"alice"}'`
- `document index orders --doc='{"name":"alice"}'`

### alias

- `alias list`
- `alias delete orders --name=orders-read`

### snapshot

- `snapshot list`

## Flag reference

Every flag each verb accepts — anything else is rejected rather than ignored.
**Bold** flags are required: omitting one does not default it, the command is
rejected before it runs. Verbs not listed here take no flags at all.

- `index list`: `--search`, `--page`, `--page-size`
- `index create`: `--shards`, `--replicas`
- `alias delete`: **`--name`**
- `document search`: `--query`, `--from`, `--size`
- `document index`: `--id`, `--doc`

## Resource authorization

The permission string for each command is one of:

- `cluster.read *` — cluster overview
- `index.read <name>` — describe
- `index.list *` — list
- `index.create <name>` — create
- `index.delete <name>` — delete
- `index.refresh <name>` — refresh
- `index.alias.read *` — alias list
- `index.alias.delete <index>` — alias delete
- `document.read <index>` — search
- `document.write <index>` — index
- `snapshot.read *` — snapshot repository list

## AI exec scope

The AI exec surface covers only the families listed above. UI panels expose
broader operations (templates, ILM, tasks, bulk, snapshots management, node
stats, index settings, mapping updates); AI does not execute those directly —
drive them from the query panel or scripted tools where you can review the
exact HTTP request before it lands.

## Defaults

New Elasticsearch assets use the `builtin:elasticsearch-readonly` and
`builtin:elasticsearch-dangerous-deny` policy groups by default. `index.delete`
and `document.write` are not in the default allow list — explicitly grant them
via the Elasticsearch operator group when needed.
