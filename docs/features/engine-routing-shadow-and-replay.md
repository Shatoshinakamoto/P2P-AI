# Engine routing shadow mode and offline replay (NR-14)

Status: built 2026-12-07, opt-in. Part of the NEXUS nodes restructure
([plan](../restructure/NEXUS-NODES-RESTRUCTURE.md) NR-14). Related:
[engine routing](engine-routing-and-auto-clusters.md), brainstorm/04 NX-2, Brainstormed.md EV-1.

## 1. Overview

Engine routing (`GATEWAY_ENGINE_ROUTING=auto`) sends heavy requests to NEXUS lanes and light ones to Ollama.
Its weights and thresholds (heavy at 0.45, light at 0.30) are a starting point. NR-14 adds two ways to measure them
before `auto` becomes anyone's default:

* **Shadow mode** (`GATEWAY_ENGINE_ROUTING=shadow`) routes every request exactly as `off`. It also works out what
  `auto` would have done, counts how often the first node would have changed, and can write a trace of request
  features.
* **Offline replay** (`engine-replay`, [command page](../commands/engine-replay.md)) replays such a trace against a
  fleet file with measured speeds. It compares `off` with `auto`, and proposes other thresholds only if they win on
  a held-out part of the trace.

## 2. How it works

```mermaid
flowchart LR
  R[chat request] --> P[plan + trust/licence filters] --> S{ENGINE_ROUTING}
  S -- off --> N[route as planned]
  S -- shadow --> C[classify + auto order, not used] --> T[(counters, JSONL trace)]
  C --> N
  T --> X[engine-replay + fleet file] --> V[report and proposal for review]
```

* `engine_shadow.go`: `engineRoute` calls `engineShadow` and returns the planned list unchanged.
* **Counters** at `GET /v1/admin/engine/shadow` (admin key):
  * `requests` and `would_reorder`;
  * `by_class` (heavy, light, neutral);
  * `first_pool`, as "actual pool -> pool auto would pick";
  * the trace file state.
* **Trace line** (`GATEWAY_ENGINE_SHADOW_FILE`):
  `{at_ms, prompt_tokens, tools, context_tokens, h, class, tier, actual_pool, shadow_pool, candidates}`.
* `engine_replay.go` runs the simulation:
  * One FIFO queue.
  * A request starts on the first node with a free slot, in the order the policy gives. The gateway's own
    `reorderInTiers`, `nexusRank` and `ollamaRank` set that order.
  * Service time is prompt / prefill + output / decode, using the speeds of the lane chosen.
  * A mixed node uses NEXUS for heavy work.
  * A NEXUS lane skips `tool_prompt_saving` of a tool-bearing prompt only when the fleet file sets it.
* **EV-1 check:**
  * Thresholds are tuned on the first 70 % of the trace (heavy 0.30..0.70, light 0.10..heavy-0.05, steps of 0.05,
    scored on p95 latency).
  * They are proposed only if they beat today's pair by 5 % on the last 30 %.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| Shadow mode changes who serves a request | The planned list is returned unchanged, after every trust and licence filter; policy headers are ignored, as with `off` | NIST AC-4 |
| The trace leaks prompts or identities | Counts and labels only: no text, model names, keys, node ids or client addresses | CWE-532, CWE-359, NIST AU-9 |
| The trace fills the disk | Append-only file, mode 0600; it stops at 64 MiB, and a write error turns it off without failing requests | CWE-400, CWE-732 |
| The trace file handle outlives the gateway | `Gateway.Close` closes it (on Windows an open handle also blocks deleting or rotating the file) | CWE-772 |
| Evolved settings applied without review | The replay only prints a proposal; the gateway's thresholds are constants; the proposal must win on a held-out tail | EV-1 guardrail, ADR-022 |
| Hostile replay input | Closed fleet shape; at most 1,024 nodes, 256 slots, 1,000,000 trace lines; every number range-checked | CWE-20, CWE-400 |
| Counters read by non-admins | Under `/v1/admin`: `adminGuard` denies other keys before routing | NIST AC-3 |

## 4. How to use it

1. On the gateway, set `GATEWAY_ENGINE_ROUTING=shadow` and `GATEWAY_ENGINE_SHADOW_FILE=/var/lib/p2p-ai/shadow.jsonl`,
   then restart.
2. After some real traffic, read `GET /v1/admin/engine/shadow` to see how often `auto` would differ.
3. Write a fleet file from measured speeds (for example `nexus-fit --json` or the desktop benchmark), then run
   `engine-replay -trace shadow.jsonl -fleet fleet.json`.
4. If the verdict proposes thresholds, review them; switching to `auto` or changing a constant is a separate,
   reviewed change.

## 5. Dependencies

Go standard library only. No new module.

## 6. Limitations and known risks

* The replay is a model, not the scheduler: one global queue, a slot-based stand-in for `scoreLocked`, no
  failover, no model loading.
* Shadow traces do not record output length, agent runs or steering, so the fleet file's `out_tokens` stands in.
  Hand-made traces may add `out_tokens`, `agent_run` and `steering`.
* The trace in the test run is synthetic. Real numbers need a shadow trace from a live gateway and measured
  fleet speeds.

## 7. Troubleshooting

| Symptom | Fix |
|---|---|
| 404 on `/v1/admin/engine/shadow` | `GATEWAY_ENGINE_ROUTING` is not `shadow` |
| `trace_stopped` says 64 MiB | Move the file away and restart, or replay it |
| `fleet file: node N needs ...` | Each node needs pool `ollama`, `nexus` or `mixed`, slots 1..256, and speeds for its lanes |
| Verdict "trace too short" | Fewer than 30 requests; record longer |

## 8. Test evidence

`HistoryTest/runs/2026-12-07_034819Z_gateway_5670c1a`: `engine_shadow_test.go` covers:

* shadow routes as off, with counters;
* the trace holds no prompt, model or node names, and is mode 0600;
* the trace parses as replay input;
* admin-only access, and 404 when off;
* the 64 MiB cap;
* nine bad inputs;
* on a synthetic two-node fixture, auto puts 100 % of heavy work on NEXUS and cuts p95 latency;
* the held-out check, and "too short" refused.

The same run includes the full gateway and syncfabric suites and an `engine-replay` run on the fixture.

Windows (2026-12-07): the PC run `HistoryTest/runs/2026-12-07_061845Z_gateway_b2cb323` failed the 0600 check (Go
reports 0666 on Windows) and could not delete the still-open trace file. The mode check now runs on POSIX only and
the file is closed on shutdown: `HistoryTest/runs/2026-12-07_065633Z_gateway_a6696d6`.
