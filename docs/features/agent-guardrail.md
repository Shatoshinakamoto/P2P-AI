# Agent guardrail for agent runs and foreman loops (opt-in)

Status: built 2026-12-08, off by default. Owner ask (2026-12-08, relayed by the coordinator): apply the
**defensive** agent-safety patterns built in nexus-engine to P2P-AI nodes and gateways. The offensive ARTEX console is
not part of P2P-AI in any form; only the safety patterns are reused.

## 1. Overview

P2P-AI agent runs already had tool allow-lists, a write guard, per-call approvals, `max_steps`, `max_tool_calls`
and untrusted tool-result framing (`{"untrusted":true,...}`, [agent runs](agent-runs.md)). The guardrail adds, as one
operator-owned profile per gateway or node:

- a **turn budget** (every proposed tool call is a turn, refused ones included),
- a **token budget** on what the model sends to tools (estimate: bytes / 4, rounded up),
- a **side-effect budget** (calls that change files, run code or write to a remote service),
- an **approval threshold** by level (`readonly` < `write` < `destructive`),
- an optional **host scope** for internet tools with a per-host rate bucket (burst 8, then 1 per second),
- a **hash-chained audit trail** of every decision.

The decision code is `internal/guardrail` (gateway module) with a byte-identical copy in the Go node module. It is a
port of nexus-engine `crates/nexus-proxy/src/mcp_nx/guardrail.rs` (commit 64b253b4, `docs/features/agent-guardrail.md`
there): same decision order, same reason codes, same audit bytes. The shared test vectors from nexus-engine pass in Go.

## 2. How it works

```mermaid
flowchart LR
  M[model proposes a call] --> G{guardrail Check}
  G -- allow --> P[existing checks: allow-list, args, roles, net policy] --> T[tool runs]
  G -- needs_approval --> A[existing approval gate: owner approves this exact call] --> P
  G -- refused --> R[fixed tool error guard_<code>, call never reaches a node]
  G --> L[tool.guard event: seq, verdict, action_sha256, chain_sha256]
```

Decision order (fail closed at each step): turns -> scope / tool id -> host rate (internet only) -> tokens -> side
effects -> approval. Tokens and side effects are only spent once the call is authorized.

**Gateway** (`agent_guardrail.go`): the check sits in `agentBudgetedCall`, before the read cache, the tool budget and
execution. A tool's level comes from the gateway's registry, never from the model: code chosen by the caller
(sandbox, exec) is `destructive`; writes, fixed programs, connector writes and approval-gated tools are `write`; the
rest `readonly`. `needs_approval` marks the call so the existing approval gate in `agentToolCall` or the connector
gate waits for the run owner (an extra wait, never a removed one). Helper runs (`spawn_agent`) have no gate, so a
guardrail approval there is refused (`guard_approval_required`). With `GATEWAY_AGENT_GUARDRAIL_HOSTS` set, internet
tools are checked as network actions on the host the net policy would reach.

**Node** (`foreman_guard.go`): the foreman loop checks each model tool call before it runs. A foreman loop is
unattended, so `needs_approval` is a refusal. `write_file` and `run_tests` are `write`; the read tools `readonly`.

**Audit trail:** each decision `n` stores `action_sha256 = SHA-256(canonical action JSON)` and
`chain_sha256 = SHA-256(prev_chain | n | action_sha256 | verdict)` (first `prev_chain` is empty). Gateway: one
`tool.guard` event per decision in the run's event log, and the run view's `guardrail` object holds the counts and
the chain head. Node: one log line per decision (`seq`, `verdict`, `chain`). Recomputing the chain from the events
detects any edited, inserted, removed or reordered entry.

Reason codes: `allow`, `needs_approval`, `out_of_scope`, `argv_not_allowed`, `bad_tool_id`, `turn_budget`,
`token_budget`, `side_effect_budget`, `target_rate`. A refused call reaches the model as tool error `guard_<code>`.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| Prompt-injected model runs many probing calls | turn ceiling counts refused calls too | OWASP LLM01/LLM10, NIST SC-5, CWE-400 |
| Runaway or costly loop | token and side-effect budgets per run | CWE-770, OWASP LLM10 |
| Model claims a harmless level | level from the operator's tool table only | NIST AC-6, OWASP LLM06 |
| Internet tool reaches hosts the operator did not list / exfiltration | deny-by-default host scope, IP literals never match, per-host bucket | CWE-918, NIST AC-3, SC-7 |
| Risky call runs unasked | approval threshold routes to the existing exact-call approval; no gate = refusal | NIST AC-3, OWASP LLM06 |
| Audit trail edited after the fact | SHA-256 chain over every decision | NIST AU-9, AU-10, CWE-345 |
| Secrets or prompt text in logs | only hashes, sequence numbers and fixed codes are recorded | CWE-532, CWE-209 |
| Bad settings silently widen the profile | settings checked at start; bad value stops the gateway / node | CWE-20, NIST CM-6 |
| Unbounded state | caps: 4,096 rules, 65,536 rate buckets, 1,048,576 audit entries (then fail closed) | CWE-770, NIST AU-5 |

Tool output framing stays as before: every tool result reaches the model inside `{"untrusted":true,...}` (the same
convention as nexus-engine `mcp_nx::frame`).

## 4. How to use it

Gateway (environment, read at start; full table in [configuration/nexus-fabric.md](../configuration/nexus-fabric.md)):

```sh
GATEWAY_AGENT_GUARDRAIL=on
GATEWAY_AGENT_GUARDRAIL_MAX_TURNS=60            # default 100
GATEWAY_AGENT_GUARDRAIL_MAX_TOKENS=200000       # default 1,000,000
GATEWAY_AGENT_GUARDRAIL_MAX_SIDE_EFFECTS=10     # default 20; -1 = read-only runs
GATEWAY_AGENT_GUARDRAIL_APPROVAL_AT=write       # default destructive
GATEWAY_AGENT_GUARDRAIL_HOSTS=docs.python.org,*.rust-lang.org   # optional
```

Read the result: `GET /v1/agents/runs/{id}` -> `guardrail {turns, tokens, side_effects, entries, refused,
head_chain_sha256}`; `GET /v1/agents/runs/{id}/events` -> `tool.guard` events.

Go node (`config.json`, [NODE-SPEC](../../P2P-AI-Nodes/spec/NODE-SPEC.md) foreman section):

```json
{ "foreman": true,
  "foreman_guardrail": { "enabled": true, "max_turns": 50, "max_side_effects": -1, "approval_at": "destructive" } }
```

`max_side_effects: -1` makes every foreman loop on this node read-only whatever grant arrives.

## 5. Dependencies

Go standard library only (`crypto/sha256`, `encoding/hex`, `net/netip`, `sort`, `strconv`, `strings`). No new module.
Go toolchain 1.27.4 (as the rest of the gateway). No CVE check needed for new packages (none added).

## 6. Limitations and known risks

- The gateway does not check workspace paths or exec argv with the guardrail: the node's fs-workspace toolkit already
  confines paths to the project copy and sandbox tools take code, not argv. The `Scope.AllowRoot` / `ArgvRules` parts
  of the package are there for parity with nexus-engine and future node runners.
- Events past the run's event cap are dropped (`events_dropped`); the run view still shows the chain head and count,
  but a full chain recompute then needs the head only.
- The audit trail is per run and kept with the run's record; it is not signed. Signing it with the gateway key is a
  possible follow-up.
- Token estimate counts what the model sends to tools, not model output (as in nexus-engine).

## 7. Troubleshooting

| Symptom | Cause / fix |
|---|---|
| Gateway exits at start with `GATEWAY_AGENT_GUARDRAIL_...` | value out of range or unknown word; see the table |
| Model gets `guard_out_of_scope` | host not in `GATEWAY_AGENT_GUARDRAIL_HOSTS`; add it (host name or `*.suffix`, no IPs) |
| Model gets `guard_turn_budget` early | raise `_MAX_TURNS`; refused calls count as turns by design |
| Every write waits for approval | `_APPROVAL_AT=write`; set `destructive` to ask only for code runs |
| Foreman report shows writes refused | node `foreman_guardrail.max_side_effects` is -1 or used up |

## 8. Test evidence

- Gateway module: [HistoryTest/runs/2026-12-08_081157Z_gateway_0e18d69](../../HistoryTest/runs/2026-12-08_081157Z_gateway_0e18d69) (pass)
  (`agent_guardrail_test.go`, `internal/guardrail` with the nexus-engine vectors).
- Node module: [HistoryTest/runs/2026-12-08_081437Z_node_0e18d69](../../HistoryTest/runs/2026-12-08_081437Z_node_0e18d69) (pass) (`foreman_guard_test.go`, identical-copy test).
