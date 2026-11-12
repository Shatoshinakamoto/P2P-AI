# `protocol/control/buf.yaml`

Configuration of the buf CLI for the control-plane schema. Added 2026-11-08.

## Location, format and loading

- Path: `protocol/control/buf.yaml` (was `p2p-ai-model-network/protocol/buf.yaml` until 2026-11-12), YAML, buf
  configuration `version: v2`.
- Read by every `buf` command run in that folder (`npm run build`, `lint`, `breaking`, see
  [../commands/proto-lint.md](../commands/proto-lint.md)). No reload: each run reads it again.

## Keys

| Key | Type | Value here | Required | Meaning |
|---|---|---|---|---|
| `version` | string | `v2` | yes | buf configuration format |
| `modules[].path` | string | `proto` | yes | folder with the `.proto` files; package `p2p.v1` must be in `proto/p2p/v1/` |
| `lint.use` | list | `[STANDARD]` | no (default STANDARD) | lint rule set |
| `lint.except` | list | `RPC_REQUEST_STANDARD_NAME`, `RPC_RESPONSE_STANDARD_NAME` | no | rules turned off (see below) |
| `breaking.use` | list | `[FILE]` | no (default FILE) | breaking-change rule set; FILE is the strictest (also checks JSON names and per-file moves) |

## Why each setting

| Setting | Reason | Security effect |
|---|---|---|
| `STANDARD` lint | buf's recommended naming and layout rules; keeps generated code predictable in every language | none directly; consistent schemas are easier to review |
| except `RPC_REQUEST_STANDARD_NAME`, `RPC_RESPONSE_STANDARD_NAME` | the one streaming RPC uses union frames named after their direction (`WorkerToGateway`, `GatewayToWorker`); message names never appear on the wire or in the JSON mapping | none |
| `FILE` breaking rules | nodes in five languages read the JSON mapping; renumbering or renaming a field could make a receiver read one field as another | prevents silent type confusion between versions (CWE-1287) |

A change to this file goes through a normal reviewed PR. Turning off a breaking rule needs a written reason in the PR,
because it allows changes that can break deployed nodes.

## Annotated example

The file itself is the annotated example; every setting has a comment.
