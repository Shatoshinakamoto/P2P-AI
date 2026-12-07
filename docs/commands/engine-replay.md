# `engine-replay`

**Purpose:** replays a request trace against a described fleet. It compares engine routing `off`, `auto` and `fit` (NR-15 predicted completion time from the fleet's speeds), and
reports an EV-1 threshold proposal only if the proposal wins on a held-out tail (NR-14,
[feature page](../features/engine-routing-shadow-and-replay.md)).

**Synopsis:** `go run ./cmd/engine-replay -trace FILE -fleet FILE [-json]`, run in `P2P-AI-Gateways/Go`.

**Privileges:** none. It runs as an ordinary user, reads two local files, opens no network connections and writes
nothing.

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `-trace` | path | (required) | JSONL trace. This is what `GATEWAY_ENGINE_SHADOW_FILE` writes. Fields: `at_ms`, `prompt_tokens`, `tools`, `context_tokens`, and optionally `out_tokens`, `agent_run`, `steering` |
| `-fleet` | path | (required) | Fleet JSON (format below) |
| `-json` | bool | false | Print the report as JSON instead of text |

**Fleet file:**

| Key | Type | Allowed values |
|---|---|---|
| `nodes[].name` | string | up to 64 characters |
| `nodes[].tier` | string | up to 32 characters; list nodes tier by tier |
| `nodes[].pool` | string | `ollama`, `nexus` or `mixed` |
| `nodes[].slots` | int | 1..256 |
| `nodes[].ollama` | object | `{prefill_tps, decode_tps}`; required for `ollama` and `mixed` |
| `nodes[].nexus` | object | `{prefill_tps, decode_tps}`; required for `nexus` and `mixed` |
| `tool_prompt_saving` | float | 0..0.9, default 0. Set it only from a measurement |
| `out_tokens` | int | 1..1,000,000, default 256 |

**Exit codes:**

* 0: report printed.
* 1: bad input.
* 2: missing flags.

**Security:** inputs are size- and range-checked (CWE-20, CWE-400). The output is a proposal for review only, never
applied automatically (ADR-022).

**Examples:**
```sh
go run ./cmd/engine-replay -trace shadow.jsonl -fleet fleet.json
go run ./cmd/engine-replay -trace shadow.jsonl -fleet fleet.json -json > report.json
```
