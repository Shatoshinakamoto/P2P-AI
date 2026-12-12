# Scheduler weight replay harness (EV-1, PRC-G-29)

Status: built 2026-12-12. Code: `P2P-AI-Gateways/Go/internal/sched/replay`, `cmd/sched-replay`.
Related: [engine replay](engine-routing-shadow-and-replay.md), brainstorm `Brainstormed.md` EV-1 to EV-4.

## 1. Overview
The gateway scheduler scores nodes with hand-set weights (`wAffinity 25, wHeadroom 10, wQueue 30, wSpeed 25,
wHealth 10, wLatency 20`). This harness replays a recorded trace against any weights vector offline so a candidate
can be compared with today's weights before anyone proposes a change. It is the fitness function for EV-2+.

## 2. How it works
Requests are sorted by `at_ms` (stable). Each goes to the highest-scoring node (ties: lowest index) using terms that
mirror `scheduler.go`: queue `wQueue/(1+inflight)`, speed relative to fastest, free-slot headroom, resident-model
affinity, health `(1-fail_rate)`, latency relative to the lowest RTT. It then waits in that node's FIFO for a free
slot. Service time = rtt + prompt/prefill + out/decode (+ `load_ms` when the resident model changes).
No clock, randomness or goroutines: same inputs give byte-identical output.
Trace line: `{"at_ms":0,"prompt_tokens":300,"out_tokens":60,"tenant":"a","model":"m"}` (counts and labels only; the
last two optional). Metrics: latency/wait p50/p95 (nearest rank), utilisation (busy slot-time / slot capacity over
the makespan, per node and fleet), fairness (Jain index of per-tenant mean slowdown, 1 = equal).
The simulator is a model, not the gateway: it does not reproduce trust filters, retries or streaming.
EV-2 seam (`search.go`): `Searcher`, `Objective`, `P95Objective`, `SplitHeldOut` (70/30) and a `NoSearch` stub that
returns `ErrNotImplemented`. No search is implemented.

## 3. How it is secure
| Threat | Control | Reference |
|---|---|---|
| Huge or hostile trace | 128 MiB, 1,000,000 lines, 4 KiB per line, 10,000 tenants, requests x nodes <= 200M | CWE-400, NIST SC-5 |
| Malformed JSON / unknown keys / trailing data | closed shape (`DisallowUnknownFields`), range checks on every number, NaN/Inf rejected | CWE-20, NIST SI-10 |
| Control characters or content in errors | labels reject control bytes; errors name line numbers only | CWE-117, CWE-532 |
| Overflow | `at_ms` <= 2^41, tokens <= 4,000,000, int64 time | CWE-190 |
| Evolved weights applied unreviewed | output is a report; acceptance needs a held-out tail (ADR-022) | EV-1 guardrail |
| Fleet/weights files | 64 KiB cap, nodes <= 1,024, slots <= 256 | CWE-400 |

## 4. How to use it
`go run ./cmd/sched-replay --trace shadow.jsonl --weights w.json --baseline` (see [command page](../commands/sched-replay.md)).

## 5. Dependencies
Standard library only. No third-party packages, so no CVE lookup applies (checked by `go.mod` unchanged).

## 6. Limitations
Simplified model (one resident model per node, no failures injected, no quality metric). Metrics are only as
representative as the trace; always judge on a held-out tail. EV-2 to EV-4 are not built.

## 7. Troubleshooting
`line N: invalid request`: unknown key or wrong type. `field out of range`: negative or oversized number or bad label.
`exceeds the work cap`: shorten the trace or fleet.

## 8. Test evidence
`go test ./internal/sched/... ./cmd/sched-replay` and `go vet` passed 2026-12-12 (determinism, hostile inputs, CLI).
Not archived in `HistoryTest/` (run recorder not used by this thread).
