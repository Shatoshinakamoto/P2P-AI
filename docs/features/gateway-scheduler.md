# Gateway scheduler: node states, VRAM reservations, scored placement, idle unload

Component: Go gateway (`P2P-AI-Gateways/Go/internal/gateway/scheduler.go`). Added 2026-11-08.
Covers [MASTER-TODO.md](../MASTER-TODO.md) section 6 items "node states", "per-device free and
reserved VRAM", "scheduler scoring with an explanation" and "reservations, unload policy and idle TTL"
(NEXT_TODO section 4). Context memory (KV cache) for long-context requests added 2026-11-09
(section 2.7). Reservations and operator states shared across gateway replicas added 2026-11-09
(section 2.8).

## 1. Overview

Before this change the gateway picked a node by "smallest tier that fits, then fewest requests in
flight", and "fits" meant the node's total VRAM was at least the model's estimate. Nothing stopped
two concurrent requests for two different big models from being sent to the same GPU, a node that
failed every request came back on its next heartbeat, an operator could not take a node out of
rotation without removing it, and nobody could see why a node was chosen.

The scheduler now:

- keeps a **memory ledger per node and per GPU** (attached nodes report each GPU; a model must fit
  on one GPU; capacity is never added up across GPUs or across peers),
- **reserves** memory for each request at the moment it is sent, atomically, so concurrent requests
  cannot over-allocate a device,
- tracks **node states**: `offline`, `quarantined`, `draining`, `provisioning`, `busy`, `ready`,
- **scores** candidates by model affinity, free memory, queue, measured speed and failure rate, and
  **explains** every decision (an admin dry-run route, and the explanation stored with each job),
- applies an **idle-TTL unload policy**: models idle longer than `GATEWAY_MODEL_IDLE_TTL_SEC` are
  released, and attached nodes get a signed `unload_model` command for them.

## 2. How it works

```mermaid
flowchart LR
  C[chat request] --> P["plan(): Registry.Candidates\nfilter, fit, score, sort"]
  P --> A["call*(): Registry.Acquire\nre-check state + fit, reserve (one lock)"]
  A -- refused: filled up since planning --> A2[next candidate]
  A -- ok --> N[node runs the request]
  N --> R["Registry.Release\nfree reservation, learn speed / faults"]
  T[maintain loop, every REBALANCE_INTERVAL_SEC] --> S["Registry.SweepIdle\nidle > TTL: release; attached: signed unload_model"]
  H[attached node capabilities / heartbeat] --> L["Registry.SetLoaded\nreported models + vram_bytes become residents"]
```

### 2.1 Devices and residents

| Node type | Devices used for fitting |
|---|---|
| Attached NODE-SPEC node with GPUs | one device per `capabilities.devices[]` entry (`vram_total_bytes`), each capped at the approved `max_vram_gb` when approval is on; at most 16 |
| HTTP-registered node (`/v1/nodes/register`) and the built-in local Ollama | one device of `vram_gb` |
| CPU node (`kind=cpu`, or an attached node without GPU memory) | one device of 80% of RAM |

A **resident** is a model the gateway believes is in a device's memory: one the node reports as
loaded (attached nodes: `loaded[]` with `vram_bytes`), or one the gateway sent requests for recently.
It holds its size (reported `vram_bytes`, else the `ModelVRAMGB` estimate) on exactly one device.

### 2.2 Fitting and reservations

For a request for model *M* needing *G* GB on node *N*:

1. If *M* is resident on *N*, the request shares it (no extra memory; `refs++`).
2. Otherwise *M* needs a device with `size >= G`. Free memory on a device is its size minus its
   residents. Idle residents (`refs == 0`) may be evicted, least recently used first, to make room;
   residents in use are never evicted. When the node reports `max_loaded_models`, an idle resident
   is evicted first if the node is at its cap.
3. Among devices that fit, the one needing the fewest evictions wins, then the tightest fit (keeps
   large GPUs free for large models).
4. A request that asks for a longer context than `GATEWAY_DEFAULT_CONTEXT_TOKENS` also needs room
   for its extra context memory on the same device, in steps 1 and 2 (section 2.7).

`Registry.Candidates` does this as a dry run for every node. `Registry.Acquire` does it again under
the registry lock immediately before the request is sent and only then records the reservation, so
two requests can never both receive the same free memory. If the node filled up between planning
and sending, `Acquire` refuses and the gateway tries the next candidate without counting a failure.
If no candidate could be reserved the client gets `503 no_capacity` with `Retry-After`.

### 2.3 Node states

| State | Meaning | Gets new work |
|---|---|---|
| `offline` | no heartbeat within `GATEWAY_HEARTBEAT_TIMEOUT_SEC` | no |
| `quarantined` | 3 failures in a row (a success or a heartbeat resets the count; a capacity refusal neither resets nor adds to it), for `GATEWAY_NODE_QUARANTINE_SEC`; or set by an admin until cleared | no |
| `draining` | set by an admin; running requests finish | no |
| `provisioning` | a model load is in progress on the node (automatic provisioning, or an admin `POST /api/pull` to that peer); it still serves its loaded models | yes |
| `busy` | requests in flight | yes, until `GATEWAY_NODE_MAX_INFLIGHT` or the node's own limits (below) |
| `ready` | online, idle | yes |

**A full node is not a failing node** (2026-11-12, found by the load test,
[commands/load-test.md](../commands/load-test.md)). When a node refuses a job because it is full (an attached node
answers `resource_exhausted` for its own concurrency or rate limit, its command queue at the gateway is full, or an
HTTP node answers 429), the gateway releases the reservation as *busy*: it tries the next candidate, counts no failure
toward quarantine, and raises the node's failure rate a little so the scoring prefers nodes with room. When every node
that was asked is full, the client gets `503 no_capacity` with `Retry-After: 1`. Before, each refusal was a failure, so
two nodes at their limit were both quarantined and the model answered 503 for 30 s at a time. The count of busy
refusals is `p2p_gateway_scheduler_busy_refusals_total` ([gateway-metrics.md](gateway-metrics.md)). Federation members
are unchanged: their `busy` answers still count toward quarantine ([federation-hub.md](federation-hub.md)).

**The node's own job limits** (2026-11-15). Every node reports `limits` `{max_concurrent_jobs, rate_limit_per_min}` in its capabilities (NODE-SPEC 7). The gateway then sends it no more jobs at once than `max_concurrent_jobs`, and keeps a mirror of its token bucket (full at `rate_limit_per_min`, refilled at that many a minute), so it skips a node that would refuse the job (`POST /v1/admin/scheduler/explain` lists it as "node is at its own job limit" or "... rate limit"). A busy refusal empties the mirror, which keeps it in step when another client uses the node. Values are whole numbers in 1-1024 and 1-100000; anything else means "not reported" and the node is routed as before. The limits only ever reduce the node's own share of work; the node still enforces them itself.

**After a node fault, a short wait for a node that is only full** (2026-11-15, found by the backend-crash chaos runs, [commands/load-test.md](../commands/load-test.md)). The plan leaves out a node at a capacity limit, so when the one node with room failed, a chat request used to get `502 upstream_error` although another node freed a slot milliseconds later. Now a chat request (streaming or not) whose attempt faulted re-plans (first after 5 ms, then with the pause doubling up to 50 ms), for at most 2 s, while some node that would serve it is only full (`GATEWAY_NODE_MAX_INFLIGHT`, or its own job or rate limit; `Registry.Saturated`), and goes to the first node it has not tried that takes it. If none does in time it gets `503 no_capacity` with `Retry-After: 1`; a request with no such node gets the old answer at once. Each node is tried at most once per request, the re-plan applies the same trust, requirement and federation filters as the first plan, and the access log line shows `failover_wait` (`node_found` or `gave_up`) and `failover_wait_ms`. Agent runs, embeddings and the tiered pre-stage do not wait (`failover_wait.go`).

**An attached node with nothing loaded serves no model** (2026-11-15). An attached node's model list is what it reports loaded on every heartbeat, and an empty list means "none" (for an HTTP node that reports no models it still means "any"). Before, a node whose backend had died counted as serving every model, so it stayed in the plan and each job sent to it was refused by the gateway and counted as a fault.

**A node that lost its network** (2026-11-15, found by the network-partition chaos runs, [commands/load-test.md](../commands/load-test.md)). An attached node that uses instant pickup sends its next heartbeat right after each answer, or after at most the hold it asked for. When its network is gone without a reset (a pulled cable, a dropped link), its held heartbeat still ends normally on the gateway's side and the answer goes nowhere, so the gateway used to keep routing to it and jobs waited the whole heartbeat timeout (30 s) before failing over. Now such a node that stays silent for `GATEWAY_NODE_ACK_TIMEOUT_SEC` (default 5) plus its hold, or does not acknowledge a job a heartbeat carried within `GATEWAY_NODE_ACK_TIMEOUT_SEC`, is taken out of routing until its next heartbeat, and the job fails over: about 6 s in the chaos runs. The gateway logs "did not heartbeat again after its last answer" or "did not acknowledge a job".

**A node that is busy with a real model** (2026-11-17, found by the first real-model load runs, [commands/load-test.md](../commands/load-test.md); runs [Python nodes](../../HistoryTest/runs/2026-11-17_124415Z_load_119d06e/RUN.md), [Go nodes](../../HistoryTest/runs/2026-11-17_130730Z_load_119d06e/RUN.md)). With `qwen2.5-coder:7b` a node's next heartbeat came about 20 s after it took a job, so the 6 s rule above failed a second job queued for it, took the node out of routing, and that also failed the job it was streaming: 9 of 103 (Python) and 2 of 50 (Go) requests were answered. The mock Ollama of every earlier soak answers at once, which is why this was never seen. Now (busy keep-alive):
- every authenticated request of a node counts as contact (`lastContact`: heartbeats, token events, command results), and the silence rules count from the latest one, so a node that streams tokens is never silent;
- a node that is running a job it acknowledged gets `GATEWAY_HEARTBEAT_TIMEOUT_SEC` (default 30 s) of silence instead of the acknowledgement timeout plus its hold; an idle node keeps the short rule, and only the gateway's own record of acknowledged jobs counts (never a node's `active_jobs` claim);
- a job a heartbeat carried counts as unacknowledged only when the node sent nothing at all for `GATEWAY_NODE_ACK_TIMEOUT_SEC` after it;
- the nodes bound their Ollama status reads on the heartbeat loop (NODE-SPEC section 4, "Heartbeats while busy"): 2 s while they have a reading to fall back on, 30 s while they have none. The 30 s bound was added on 2026-11-21: on the PC, Ollama with 54 installed models took about 2.3 s for every `/api/tags`, so with only the 2 s bound no read ever finished and the nodes never advertised a model.

A node that is really gone still leaves routing: an idle one after about 6 s as before, a busy one after the heartbeat timeout (its running job then fails over with a node error). [commands/busy-heartbeat-e2e.md](../commands/busy-heartbeat-e2e.md) checks it end to end.

A heartbeat does **not** lift an automatic quarantine early (before, a heartbeat reset the failure
count, so a node that answered heartbeats but failed every request kept getting work). Admin
overrides are kept by node name, so a drained node stays drained if it re-registers.

The model lists (`GET /v1/models`, `/v1/models/{id}`, `/api/tags`, `/api/ps`, `/api/show`) use
the same states ([gateway-api-routes.md](gateway-api-routes.md)). An `offline`, `quarantined` or
`draining` node contributes no models. A `busy` node keeps its models listed, even at
`GATEWAY_NODE_MAX_INFLIGHT`, so the lists do not change with load.

### 2.4 Scoring

Tier order comes first, as before: the smallest tier whose nodes can serve the model is tried first
(`climb`), and `tiered` mode still puts the highest tier last for the final answer. Inside a tier the
nodes are ordered by score (0-120, higher first; ties by name). The score is a pure function of the gateway's own state, so the same state always gives the same order:

| Component | Weight | Value |
|---|---|---|
| `affinity` | 25 | model already resident on the node (no load time, no eviction) |
| `headroom` | 10 | share of the chosen device still free after placement |
| `queue` | 30 | `30 / (1 + requests in flight)` |
| `speed` | 25 | measured tokens/s (EWMA of Ollama `eval_count / eval_duration`) relative to the fastest online node; 12.5 until measured. Without `eval_duration`, or when it implies more than 100,000 tokens/s, the gateway's own wall-clock time of the request is used instead. Attached nodes send `eval_duration` in their `completed` event since 2026-11-09 (NODE-SPEC 3.3) |
| `health` | 10 | `10 × (1 − failure rate)`, failure rate an EWMA of request outcomes |
| `latency` | 20 | how soon the node starts answering, relative to the quickest online node: `20 × min start / its start`, 10 until measured. The start is an EWMA of the time from sending the job to the first chunk of a stream (measured by the gateway), or for a whole answer the gateway's wall time minus the node's `eval_duration`; starts under 5 ms count as 5 ms, and a start outside (0, 600] s is not recorded. Added 2026-11-15: a node that waits for its next heartbeat to pick a job up (about 1 s in the PC load runs, against about 10 ms with instant pickup, NODE-SPEC 4) now ranks below one that starts at once. The node's language is not an input: the measurement covers it, cannot be claimed by the node, and also tells apart two nodes of the same language on different hardware. The explanation shows `start_s` per candidate. Since 2026-11-15 the part of a node's start above the quickest node's fades with a 10 s half-life while the node gets no new sample (`start_s_effective` in the explanation), so a node that was slow for a while (a degraded link) is tried again and re-measured instead of starving; one that is still slow costs about one slow request a minute. |

Affinity is worth less than an empty queue: a warm node with four requests queued loses to an idle,
faster node that still has to load the model. Latency decides between nodes that are otherwise alike: between two idle nodes with the model loaded, the one that starts sooner gets the job.

### 2.5 Explanations

- `POST /v1/admin/scheduler/explain` `{"model": "llama3.2:1b", "context_tokens": 32768, "trust": "trusted"}`
  (`context_tokens` optional, 1-131072, explains a request with that `num_ctx`; `trust` optional,
  default `public`, explains a request that needs that level, and nodes below it are listed as
  excluded with the reason) returns, without reserving anything,
  every candidate in routing order with its score breakdown, device, free memory after placement and
  models it would evict, plus every excluded node with the reason ("node is draining", "model does
  not fit on any single device", "no device has enough free memory (reserved by running requests)",
  "model with the requested context does not fit on any single device", "no room on the model's
  device for the requested context (KV cache)", "model not available on node", ...). `context_gb`
  is the extra context memory the explained request would reserve.
- `GET /v1/jobs/{id}` with the admin key includes `schedule`: the breakdown for the node that served
  the job. Job owners do not see it (it names nodes).
- `/metrics` has `p2p_gateway_scheduler_nodes{state}`, `p2p_gateway_scheduler_device_memory_gb{kind}`,
  `p2p_gateway_scheduler_quarantines_total` and `p2p_gateway_scheduler_idle_unloads_total`, with no node names
  ([gateway-metrics.md](gateway-metrics.md)).
- `GET /v1/status` node entries now carry `state`, `devices[]` (`total_gb`, `reserved_gb`, `free_gb`),
  `resident_models[]` (`model`, `digest` when reported, `gb`, `device`, `in_use`, `idle_s`,
  `unloading`, `context_gb` while long-context requests hold extra memory), `tokens_per_s`, `failure_rate`, `served`, and `admin_state` / `quarantined_for_s`
  when set.

### 2.6 Idle TTL and unload policy

Every `GATEWAY_REBALANCE_INTERVAL_SEC` the gateway releases residents that are idle (no request
using them) for longer than `GATEWAY_MODEL_IDLE_TTL_SEC` (default 900 s; 0 turns the policy off):

- **HTTP nodes and the local Ollama:** the accounting is released. Ollama unloads idle models by
  itself (its own `keep_alive`, and it evicts idle models when it needs room), and the gateway's
  eviction rule (2.2) mirrors that.
- **Attached nodes:** the gateway queues a signed NODE-SPEC `unload_model{digest}` command. The node's
  last loaded model is always kept, because NODE-SPEC nodes auto-load a model when none is loaded and
  would only load it again. While an unload is pending the model is not routed to that node. If the
  node still reports the model after the grace period (twice the heartbeat timeout, at least 10 s)
  it is treated as loaded again.

### 2.7 Context memory (KV cache) for long contexts

A model's memory estimate covers an ordinary context. Before this change a request could ask for
any `num_ctx` up to 131072 tokens, and the gateway reserved the same memory as for a short request,
so one client could make a node allocate far more than it has: the node then thrashes, fails the
request, or evicts other work.

Now a request whose `options.num_ctx` is above `GATEWAY_DEFAULT_CONTEXT_TOKENS` (default 4096, the
context the estimates already cover) also reserves its **extra context memory**:

```
context_gb = GATEWAY_KV_CACHE_RATIO × model_estimate_gb × (num_ctx − GATEWAY_DEFAULT_CONTEXT_TOKENS) / 1000
```

With the default ratio of 0.025, an 8B model (estimate 5.8 GB) asking for a 32k context reserves
about 4.2 GB more, so it is placed on a 12 GB GPU but not on an 8 GB one. The figure is a
conservative rule of thumb across common models, not a per-model measurement.

- Planning (`Registry.CandidatesKV`) leaves out nodes without room, and the reservation
  (`Registry.AcquireKV`) checks again right before sending, under the same lock as the model
  reservation.
- The extra memory sits on the model's device next to the model. A resident model is still shared,
  but each long-context request needs room for its own context memory. Running requests' context
  memory adds up and is freed when each request ends (`Registry.Release`).
- Requests without `num_ctx`, or with one at or below the default, reserve exactly what they did
  before. `GATEWAY_KV_CACHE_RATIO=0` turns this off.
- `GET /v1/status` shows `context_gb` on a resident model while requests hold it, and the device's
  `reserved_gb` includes it.

### 2.8 Several gateway replicas (shared state)

With `GATEWAY_REDIS_URL`, several replicas route to the same HTTP-registered nodes
([gateway-shared-state.md](gateway-shared-state.md)). Each replica's ledger only sees its own
requests, so the scheduler also uses Redis (`shared_sched.go`):

- **Memory reservations.** After the replica's own fit check, a request on a shared node reserves
  its memory in Redis for the chosen device: the model's estimate, counted once per device however
  many requests on however many replicas use it, plus the request's extra context memory
  (section 2.7), which adds up per request. One Lua script on the Redis clock drops expired
  reservations, adds up the live ones and admits the request only if the total fits the device;
  otherwise the node is skipped and the next candidate is tried. The call runs outside the
  registry lock and the fit is checked again afterwards. Reservations are renewed while the
  request runs, removed at release, and expire 30 seconds after a replica crashes.
- **Redis outage.** If Redis cannot answer (or holds a reservation that cannot be parsed), the
  replica's own ledger alone decides, still limited per replica, like the shared rate limits.
  `p2p_gateway_scheduler_shared_reservations_total{result="no_room"|"unavailable"}` counts the
  refusals and the ledger-only placements.
- **Operator states.** `POST /v1/admin/nodes/state` writes the drain, quarantine or clear to Redis
  first and answers 503 `shared_state_unavailable` if Redis cannot store it (nothing changes on any
  replica). Every replica applies the states on its 2-second refresh. A clear (`ready`) also lifts
  each replica's automatic quarantine of that node once.
- **Not shared:** the automatic quarantine after repeated failures, measured speed and failure
  rates (each replica's own observations), and everything about attached nodes, which only the
  replica holding the attachment can route to until replicas phase 2
  ([gateway-replicas.md](gateway-replicas.md)).

## 3. How it is secure

Threat model (STRIDE): the inputs are node reports (untrusted: a node can lie about its GPUs and
loaded models), admin calls (trusted after authentication), and concurrent client requests (an
attacker can send many at once).

| Threat | Control | Reference |
|---|---|---|
| Concurrent requests over-commit a GPU (denial of service, out-of-memory failures on a provider) | check-and-reserve in one critical section (`Registry.Acquire`), re-checked right before sending; only idle residents can be evicted | CWE-362, CWE-770, NIST SC-5 |
| A client asks for a huge context (`num_ctx` up to 131072) so the node allocates more memory than it has | requests above `GATEWAY_DEFAULT_CONTEXT_TOKENS` reserve their extra KV-cache memory on the model's device at planning and again at reservation; concurrent long-context requests add up; the explain route's `context_tokens` is range-checked | CWE-400, CWE-770, CWE-20, NIST SC-5 |
| A node lies about its GPUs or model sizes | values are clamped (`clampNum`), capped by the operator approval (`max_vram_gb`), at most 16 devices and 16 residents per node; used only for comparisons, never as allocation sizes or unchecked indexes | CWE-20, CWE-345, CWE-129, CWE-400 |
| Capacity of several peers or GPUs is added up to place a model that fits none of them | a model must fit one device; peers are never summed | CWE-770 |
| A failing node keeps receiving work | quarantine after 3 failures in a row for a fixed time; heartbeats do not lift it; admin quarantine | NIST SI-17 (fail-safe) |
| A node fault holds requests, sends them to a node they may not use, or makes the gateway ask a busy node again and again | the failover wait is bounded (2 s and the request's own context), re-plans with the same filters as the first plan, reserves through `Registry.Acquire`, and tries each node at most once per request | CWE-400, CWE-770, NIST AC-4, SC-5 |
| Unauthorised drain/quarantine or topology disclosure | admin key required for the explain and state routes; job explanations shown to admins only | NIST AC-3, AC-6, CWE-200 |
| Injection through admin input | closed set of states; node names and model names are allow-listed (`nameRe`, `modelNameRe`) | CWE-20, CWE-117 |
| Forged unload commands | unloads use the existing Ed25519-signed, short-lived, nonce-protected command envelopes; the node's own policy still decides | CWE-345, CWE-294 |
| Several replicas together over-commit a shared node's GPU, or keep routing to a node an operator drained through another replica | per-device memory reservations in Redis, checked and added atomically on the Redis clock; operator states stored in Redis first and applied by every replica; a state change Redis cannot store is refused (503); during an outage each replica's own ledger still limits the node | CWE-770, CWE-362, CWE-636, NIST SC-5, SI-17 |
| Audit | every admin state change is logged (node name and state only) | NIST AU-2, AU-12 |
| Sensitive data in explanations or logs | explanations hold node names, sizes and scores only; never prompts, tokens or keys | CWE-532 |

These are engineering controls; they do not by themselves make a deployment compliant with any
standard. Formal compliance requires an assessment.

## 4. How to use it

1. Defaults need no setup. Optional variables (also passed through by the root `docker-compose.yml`):

   | Variable | Type | Default | Allowed | Meaning |
   |---|---|---|---|---|
   | `GATEWAY_MODEL_IDLE_TTL_SEC` | seconds | `900` | 0-604800 | release (and on attached nodes unload) a model idle this long; `0` = never |
   | `GATEWAY_NODE_QUARANTINE_SEC` | seconds | `30` | 1-86400 | how long a node with 3 failures in a row is skipped |
   | `GATEWAY_NODE_ACK_TIMEOUT_SEC` | seconds | `5` | 1-3600 | an attached node that does not acknowledge a job a heartbeat carried within this time, or that asked to be held and does not heartbeat again within this time plus its hold, is out of routing until its next heartbeat; the job fails over (section 2.3). Counted from the node's latest request of any kind; a node running an acknowledged job gets `GATEWAY_HEARTBEAT_TIMEOUT_SEC` instead (busy keep-alive, 2026-11-17) |
   | `GATEWAY_NODE_MAX_INFLIGHT` | integer | `0` | 0-100000 | per-node cap on concurrent requests; `0` = no cap (the node's own limits still apply) |
   | `GATEWAY_KV_CACHE_RATIO` | number | `0.025` | 0-1 | GB of context memory reserved per 1,000 tokens above the default context, per GB of model estimate; `0` = off (section 2.7) |
   | `GATEWAY_DEFAULT_CONTEXT_TOKENS` | integer | `4096` | 256-131072 | the context the model estimates already cover; requests asking for more reserve extra memory |

   Out-of-range values stop start-up with a clear error. The admin GUI's config wizard
   ([gateway-admin-gui.md](gateway-admin-gui.md)) offers the same settings with the same ranges,
   under "nodes".

2. See why a node would be chosen:

   ```bash
   curl -s -H "Authorization: Bearer $GATEWAY_ADMIN_KEY" -H 'Content-Type: application/json' \
     -d '{"model":"llama3.2:1b"}' http://127.0.0.1:8080/v1/admin/scheduler/explain
   ```

3. Drain a node before maintenance, then bring it back:

   ```bash
   curl -s -H "Authorization: Bearer $GATEWAY_ADMIN_KEY" -H 'Content-Type: application/json' \
     -d '{"node":"gpu-box-1a2b3c","state":"draining"}' http://127.0.0.1:8080/v1/admin/nodes/state
   # ... wait until /v1/status shows inflight 0 for it ...
   curl -s -H "Authorization: Bearer $GATEWAY_ADMIN_KEY" -H 'Content-Type: application/json' \
     -d '{"node":"gpu-box-1a2b3c","state":"ready"}' http://127.0.0.1:8080/v1/admin/nodes/state
   ```

   `state` is one of `draining`, `quarantined` (no work until cleared) or `ready` (clears both and any
   automatic quarantine). Unknown node: 404. Anything else: 400.

4. See why a finished job went where it did: `GET /v1/jobs/{id}` with the admin key, field `schedule`.

## 5. Dependencies

None added: Go standard library only (`math`, `regexp`, `sort`, `strings`). No new third-party module,
so the dependency set and its CVE status are unchanged from the previous release. `govulncheck`
could not be run in the build sandbox on 2026-11-08 (the proxy refused `vuln.go.dev`, HTTP 403); run
it yourself with `cd P2P-AI-Gateways/Go && go run golang.org/x/vuln/cmd/govulncheck@latest ./...`.

## 6. Limitations and known risks

- **Several replicas.** With `GATEWAY_REDIS_URL`, running requests' memory on shared
  (HTTP-registered) nodes and operator states are shared (section 2.8). Still per replica: each
  ledger's idle residents (a model another replica loaded and left idle is not counted; the node's
  Ollama evicts idle models itself), the automatic quarantine, speed and failure rates, and attached
  nodes (exact ledger on the one replica that holds them, until replicas phase 2). During a Redis
  outage each replica limits shared nodes with its own ledger only.
- **Estimates.** Models without a reported size use the tag estimate (`params_b × 0.6 + 1` GB, or
  `GATEWAY_MODEL_VRAM_GB`). Context memory above the default context uses one ratio for every model
  (section 2.7), so it over-reserves for some models (large models with grouped-query attention)
  and may under-reserve for models with unusually large KV caches; raise `GATEWAY_KV_CACHE_RATIO`
  for those. It can also over-reserve because Ollama shares one KV allocation between parallel
  requests and an attached node's `vram_bytes` report may already include it; it never reserves
  less than the formula. Requests within the default context share the resident model's
  reservation as before.
- **Unknown device placement.** A node's `loaded[]` report does not say which GPU holds a model; the
  gateway books it on the GPU with the most free memory.
- **HTTP nodes cannot be told to unload.** For them the idle TTL only releases the gateway's
  accounting; Ollama's own `keep_alive` decides when memory is really freed.
- **Attached nodes only serve models they already have loaded**, unless the model catalog's opt-in
  auto-provisioning is on ([model-catalog.md](model-catalog.md)), or an admin uses `POST /api/pull`.
  Both send a signed `load_model` through the same helper (`nodeAttach.loadModel`) and mark the node
  `provisioning` through `Registry.SetProvisioning`.
- The scoring weights are fixed constants; tune them only with measurements from a real fleet.
- **Failover wait.** Fixed at 2 s, re-planning after 5 ms first and then at most every 50 ms (not configurable), so a
  waiting request re-plans up to about 45 times. Chat completions only: agent runs, embeddings and the tiered pre-stage
  fail over without waiting.
- **No admission queue, by decision (2026-11-16).** When every node for the model is only full and nothing failed, the
  request gets `503 no_capacity` with `Retry-After` at once; the short wait above runs only after a node fault. This
  keeps the gateway's backpressure immediate and holds no extra connections under overload. Seen at the moment a
  node's backend died in the chaos runs of 2026-11-15 (2 of 274 requests).

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `503 no capacity for this model` although nodes are online | Run the explain route. Common reasons: every node is `draining`/`quarantined`; the model is larger than any single GPU; running requests hold the memory (wait and retry, `Retry-After: 2`); the node does not list the model. |
| `503` "a node failed and every other node for this model is busy; retry shortly" | One node failed (check its logs) while every other node for the model stayed at a capacity limit for 2 s; the access log shows `failover_wait=gave_up`. Retry after `Retry-After`; if it happens often, add capacity or raise the nodes' `max_concurrent_jobs`. |
| The log says a peer "did not heartbeat again after its last answer" or "did not acknowledge a job" | The node lost its connection without a reset, or was stuck (sent nothing at all) longer than `GATEWAY_NODE_ACK_TIMEOUT_SEC` (plus its hold; the heartbeat timeout while it runs a job). It is routed again with its next heartbeat. Check the node's network and logs; a node older than 2026-11-17 can stall its heartbeats on a slow Ollama, so update it first ([commands/busy-heartbeat-e2e.md](../commands/busy-heartbeat-e2e.md) reproduces that). Raise `GATEWAY_NODE_ACK_TIMEOUT_SEC` only if a healthy node is often slow to answer. |
| A node is skipped with `node is quarantined` | It failed 3 requests in a row. Check its logs; it comes back after `GATEWAY_NODE_QUARANTINE_SEC`, or clear it with state `ready`. |
| A node shows `unloading: true` for long | The node did not apply the `unload_model` (its policy refused it, or it is offline). After the grace period the model is treated as loaded again. |
| Start-up fails with `GATEWAY_NODE_QUARANTINE_SEC must be 1..86400` (or the other two) | Fix the value; out-of-range scheduler settings are refused on purpose. |
| The explain route answers 400 `invalid model` | Model names must match `[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,199}`. |
| `503 no capacity` on one replica of several although the explain route shows room | Other replicas' running requests hold that GPU (shared reservations, section 2.8; the explain route shows this replica's ledger only). `p2p_gateway_scheduler_shared_reservations_total{result="no_room"}` rises. Wait, or add capacity. |
| `POST /v1/admin/nodes/state` answers 503 `shared_state_unavailable` | Redis could not store the change, so no replica applied it. Retry when Redis is back. |
| `503 no capacity` only for requests with a large `num_ctx` | The explain route with `context_tokens` shows "requested context" reasons: no node has room for the model plus its context memory. Use a smaller `num_ctx`, a node with a bigger GPU, or (if your models need less KV cache than the rule of thumb) a lower `GATEWAY_KV_CACHE_RATIO`. |
