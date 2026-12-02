# Go node upstream scheduler (several gateways or Dev-Orchestrators)

ADR-039 phase M1a, built 2026-12-01. Plan: [multi-upstream-dev-orchestrators-plan.md](multi-upstream-dev-orchestrators-plan.md).
Spec: `P2P-AI-Nodes/spec/NODE-SPEC.md` sections 7 and 10.

## 1. Overview

A Go node will be able to serve more than one upstream: its main gateway plus other gateways or the owner's
Dev-Orchestrators. Serving more upstreams must never overload the computer. M1a adds the part that decides which
upstream's job runs next: one shared job cap, a small bounded queue per upstream, and two modes.

- **main-first** (default): the main upstream always wins. Other upstreams are standby and only get work while the
  main one is quiet or offline.
- **parallel**: upstreams share the slots fairly by weight.

M1a does not yet open extra connections; the node still has one gateway, its main upstream. With one upstream the
queue is off and the node behaves exactly as before (admit, or refuse with `resource_exhausted`). M1b adds the extra
sessions, M1c the setup flags.

## 2. How it works

```mermaid
flowchart LR
  G1[main gateway] -->|run_inference| S{Scheduler}
  G2[standby upstream] -->|run_inference| S
  S -->|slot free and allowed| R[Executor.Run]
  S -->|no slot| Q[(queue per upstream, depth <= 16)]
  Q -->|slot freed: Kick| R
  Q -->|queue_wait_s passed| E[error resource_exhausted]
```

- `internal/node/scheduler.go`: `Scheduler` holds the cap (`max_concurrent_jobs`), the running count per upstream and
  the queues. `Submit` either starts a job, queues it (`queued`), or refuses it (`resource_exhausted`, `unavailable`).
  `Done` frees a slot and starts the next allowed waiter. A queued job that waits longer than `queue_wait_s` fails.
- Main-first: the main upstream can always use a free slot. A standby upstream starts a job only if the main one has
  nothing queued, sent no job for `main_idle_s` (or is offline), and `reserve_for_main` slots would still be free.
  Waiting main jobs are started before any standby job.
- Parallel: each upstream's share is `ceil(cap * weight / total weight)`. It may run more than its share only while no
  other upstream is waiting. Waiters are started in turn (round robin).
- `AllowLoad(up)`: a model load for a standby upstream is refused while the main upstream is running or waiting, so a
  standby request cannot evict the main model.
- `executor.go`: `Submit(up, id, start, expire)` checks rate limit, duplicates and shutdown first, then asks the
  scheduler. `Release` frees the slot when `Run` ends; `Cancel` removes a queued job. `Shutdown` expires every queued
  job (`unavailable`).
- `node.go`: `run_inference` goes through `Exec.Submit` for the main upstream. The heartbeat `status` adds
  `available_slots`, `queued` and `standby` (gateways ignore unknown status keys until M2 reads them).

## 3. How it is secure

| Threat | Control | Standard |
|---|---|---|
| A busy upstream (or many upstreams) exhausts CPU, RAM or GPU | One global cap for all upstreams; per-upstream queues bounded (0-16) and timed (1-300 s) | CWE-400, CWE-770, NIST SC-5 |
| A standby upstream starves the main one | main-first: reserve slots, main jobs first, standby only while main idle | NIST SC-5, AC-6 (least privilege for secondary upstreams) |
| A standby request evicts the main model | `AllowLoad` refuses standby loads while main is busy | CWE-400 |
| An unknown upstream name gets slots | `Submit` refuses names the scheduler was not built with | CWE-20, deny by default |
| Bad config values (huge queues, waits) | `validateUpstreamPolicy` allow-lists every key; out of range is a config error at start | CWE-20, ASVS V5.1 |
| Jobs lost or leaked on shutdown | Queued jobs expire with `unavailable` and leave the drain wait group | CWE-404 |
| Race conditions between timers and slot release | All state under one mutex; callbacks run outside the lock; tests run with `-race` | CWE-362 |

No new network input, credentials or files. No new dependencies.

## 4. How to use it

Defaults need no change. To tune, add keys to `node.json` (Go node only):

```json
{
  "max_concurrent_jobs": 4,
  "upstream_mode": "main-first",
  "max_upstreams": 4,
  "queue_depth": 2,
  "queue_wait_s": 20,
  "main_idle_s": 30,
  "reserve_for_main": 1
}
```

| Key | Type | Default | Allowed | Meaning | Security note |
|---|---|---|---|---|---|
| `upstream_mode` | string | `main-first` | `main-first`, `parallel` | How slots are shared | `main-first` keeps the owner's main gateway first |
| `max_upstreams` | int | 4 | 1-8 | Upstreams the node may serve (used from M1b) | Lower is less exposure |
| `queue_depth` | int | 2 | 0-16 | Jobs that may wait per upstream (0 = refuse when full) | Bounded memory (CWE-770) |
| `queue_wait_s` | int | 20 | 1-300 | Longest wait before `resource_exhausted` | Bounded waits |
| `main_idle_s` | int | 30 | 0-3600 | Quiet time of the main upstream before standby work starts | Higher favours main |
| `reserve_for_main` | int | 1 | 0-64 (lowered to cap-1 when larger) | Slots standby upstreams may never take | Keeps room for main |

With a single upstream, `queue_depth` and `reserve_for_main` are ignored (behaviour as before M1).

## 5. Dependencies

None added (Go standard library `sync`, `time`). CVE check: not applicable for new code; `govulncheck ./...` covers the
module.

## 6. Limitations and known risks

- Until M1b the node has one upstream, so modes and queues have no visible effect yet.
- Weights per upstream are fixed at 1 until M1b adds the `upstreams` list.
- The heartbeat fields are informational until the Go gateway reads them (M2).

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `config: upstream_mode must be main-first or parallel` | Typo in `upstream_mode` |
| `config: reserve_for_main must be 0 to 64` | Out of range; values above `max_concurrent_jobs - 1` are lowered to it automatically |
| Jobs fail `resource_exhausted` after a wait | Queue full or `queue_wait_s` passed; raise `max_concurrent_jobs` only if the hardware has room |
| Standby work never starts | Main gateway keeps sending work, or `main_idle_s` is high; use `parallel` if both should share |

## 8. Test evidence

- Cloud: `go test ./internal/node -run 'Sched|ValidateUpstream' -race -count=3` and full `go test ./...`, `go vet ./...`
  (2026-12-01) — see the HistoryTest run linked in the PR.
- Cloud runs: `HistoryTest/runs/2026-12-02_000001Z_node-go_4a9ddce` (33 pass), `HistoryTest/runs/2026-12-02_000005Z_node-go_4a9ddce` (12 packages pass).
- PC: local-ci run pending.
