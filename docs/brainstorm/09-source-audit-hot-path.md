# 09 · Source audit of the request hot path: what limits speed today, line by line

<!--
  Purpose: a line-level audit of the path every answer takes: client -> gateway scheduler -> signed run_inference
  -> Go node -> Ollama -> token events -> gateway -> client. Each finding names the file and line, explains the
  limit with arithmetic (scripts/capacity_model.py sections 13 and 16), and proposes the smallest fix with its
  security notes and a test. Part of the Brainstormed.md notebook (Pass 6).
  Trust boundaries touched (when built): node -> gateway event channel (authenticated session, untrusted content),
  client options -> signed node command (validated input), scheduler state (internal).
  Status: audit 2026-12-03 at commit e5e7b4e (branch arena/ba6119b1-p2p-ai). Read-only: no Go code changed (no Go
  toolchain in the audit sandbox). Every fix below needs its Go test and a measurement before merge.
-->

**Status:** audit of the code at commit `e5e7b4e`. The findings are read from source and are not yet reproduced by
a measurement. Section 8 lists the measurement for each finding. Line numbers refer to that commit.

**Update, Pass 9 (2026-12-04, ADR-053):** **A1 and A9 are built and tested** in the Go node
([13 §1](13-serving-phases-energy-and-queues.md)).
- **A1:** a per-job sender in `executor_sender.go`. The mock measurement at 100 ms is 78 → 165 tok/s, which meets
  the §8 criterion of "≥ 95 % of local decode": 1.21 s for a 1 s decode, with the remainder in the first and last
  round trips.
- **A9:** a per-job context and `Ollama.StreamCtx`. A 30 s fake prefill is cancelled in 0.20 s, which meets the §8
  criterion of "closed within 1 s".
- **Gateway:** `/v1/node/events` now reads authenticated peers with a 64 KiB body floor, so batches cannot hit a
  lowered `GATEWAY_MAX_BODY_BYTES`.
- **Still open:** the live PC → VPS run, the other node ports (D44), and A2 to A8.

**Scope.** These files make up the hot path:

* `P2P-AI-Gateways/Go/internal/gateway/`: `scheduler.go` (1,271 lines), `node_attach.go` (1,828), `server.go`
  (3,262) and `options.go`.
* `P2P-AI-Nodes/Go/internal/node/`: `executor.go` (505), `node.go`, `ollama.go` and `config.go`.

The control plane stays out of the tensor path (ADR-001), and nothing here changes that.

## Summary

| # | Finding | Where | Effect (model) | Fix size |
|---|---|---|---|---|
| A1 | **Streaming is capped at 8 tokens per network round trip** | `executor.go:472`, `node.go:277`, `node.go:140` | Per-job tok/s ≤ 8 / round trip. A 7900 XT (169 tok/s bound) streams at most 80 tok/s at 100 ms, and every GPU is capped at 53 tok/s at 150 ms | S (node only) |
| A2 | **Client `num_ctx` is passed to Ollama unchanged, so models reload** | `node_attach.go:1336` → `ollama.go:360`; any integer 1..131072 allowed (`options.go:46`, `server.go:2382`) | Two callers asking 8000 and 8192 force a model reload each time they alternate. The repo's own measurement of a reload is 55–62 s for Qwen2.5-32B on the PC | S (node) + S (gateway affinity) |
| A3 | **Speed score mixes models** | `scheduler.go:881` (one tok/s EWMA per node), `scheduler.go:556` (`maxTPS` across all nodes and models) | A node that served a 1B model looks 10–20x "faster" than one serving a 32B model, so big-model nodes lose up to 25 score points for doing harder work | S |
| A4 | **The tier-first sort means queue length can never move work to an idle higher tier** | `scheduler.go:612` (lexicographic: tier, then score); `GATEWAY_NODE_MAX_INFLIGHT` default 0 = no cap | An edge node with 3 queued jobs ranks above an idle mid node; the `queue` weight (30) only reorders inside one tier | M |
| A5 | **Each request builds an explanation map for every node under one global lock** | `scheduler.go:573–627` (`rankLocked`), `:599`, `scoreLocked` `why` map | O(N) map allocations per request inside `r.mu`. With 1,024 nodes (the attach cap) this is the gateway's serial section | M |
| A6 | **The full answer is sent twice for every answer ≥ 1 KiB** | `executor.go:501` (always gzip+base64), used only at `node_attach.go:1629` (non-streamed rebuild after a hash mismatch) | About +47 % bytes per answer (gzip ≈ 0.35x, base64 x4/3), for a fallback that almost never runs | S |
| A7 | **Slot settings are coupled but configured separately** | `config.go:215` `MaxConcurrentJobs: 2`; `setup.sh` `OLLAMA_NUM_PARALLEL=2` | Raising one without the other either queues on the node or idles Ollama slots (RT-1 / D1) | S (setup) |
| A8 | KV rule of thumb is 0.63x to 4.91x off | `scheduler.go` `KVExtraGB` | Already D2 / RT-2 | — |
| A9 | **Cancel does not stop prefill** | `ollama.go:376` and `:378` (`inferStream(context.Background(), …)`); `executor.go:323` `Cancel` is seen only when the next chunk arrives | A cancelled 32k-token prompt keeps the GPU busy for its whole prefill: 49.9 s on an RTX 3060, 832 s on DDR5 CPU (calculations.md §16), blocking a slot that the gateway already counts as free | S (node only) |

## 1. A1: the streaming ceiling (the biggest software-only win found)

**What the code does.**
* The stream callback in `executor.go` collects tokens into `pending`. It flushes when `len(pending) >= 8`, after
  200 ms, or when the answer ends (line 472).
* `flush()` calls `e.send`, which is `n.postEvent` (`node.go:140`).
* `postEvent` makes a **synchronous** authenticated HTTPS POST to `/v1/node/events`, and returns only when the
  gateway has answered (`node.go:277–285`).
* The comment there gives the reason: events of one job are sent in order, one at a time, so that a retry never
  reorders them. That property is correct and must be kept.

**Why that caps throughput.**
* Ollama keeps generating while the POST is in flight, and the chunks wait in the TCP buffer.
* When the callback resumes, it reads them quickly, reaches 8 again and posts again.
* So one batch of 8 takes `max(8 / decode, RTT)`, and the job rate is `min(decode, 8 / RTT)`.

calculations.md section 13 (qwen2.5:7b Q4_K_M upper bounds):

| Round trip | CPU DDR5 (19) | RTX 3060 (76) | RX 7900 XT (169) | RTX 4090 (213) |
|---:|---:|---:|---:|---:|
| 20 ms (same city) | 19 | 76 | 169 | 213 |
| 50 ms | 19 | 76 | **160** | **160** |
| 100 ms (cross-country) | 19 | 76 | **80** | **80** |
| 150 ms (intercontinental) | 19 | **53** | **53** | **53** |

**The fix: one sender per job with adaptive batching.** This is Nagle's algorithm in reverse, and the Ford
lesson: never let the line wait on the truck.

```text
stream callback:  append token to pending; signal sender (non-blocking)
sender goroutine: loop { wait for signal or done;
                         take ALL of pending (cap 16 KiB of text or 512 tokens);
                         POST it; retries keep order because there is only one sender }
```

* **Order and integrity are unchanged.**
  * Each job still has one sender, so events stay in order.
  * `token_events` and `result_sha256` still prove completeness: the gateway's `collect` already accepts any
    number of tokens per event.
* **The batch size adapts by itself** to `decode × RTT`: 17 tokens at 100 ms on a 7900 XT. The rate becomes the
  full decode rate, and the number of POSTs per answer falls, which also lightens the gateway.
* **Security.**
  * The per-event size cap keeps the gateway's body limit and `maxJobEvents` meaningful (CWE-770).
  * The sender's queue is bounded, and it stops when the job is cancelled (CWE-400).
  * Nothing new crosses the trust boundary: these are the same event types with longer token strings.
* **Test.**
  * A fake gateway delays each POST by 100 ms while a fake Ollama emits 500 tokens at 200 tok/s.
  * Before the fix: about 80 tok/s. After: about 200 tok/s.
  * The hash and the token-event count must match in both cases. There are existing executor tests to extend.
* **Do not** remove the in-order guarantee by posting events in parallel. A lost or reordered token event already
  fails the job (`data_loss`) by design.

## 2. A2: `num_ctx` reload thrash

**What the code does.**
* The gateway accepts `options.num_ctx`, any integer from 1 to 131072 (`options.go:46`, `server.go:2382`).
* It copies it into the signed command as `context_tokens` (`node_attach.go:1336`).
* The node sets `options["num_ctx"]` for Ollama (`ollama.go:360`).
* Ollama keeps one runner per loaded model with a fixed context. The repo's own command page says "changing
  `num_thread`, `num_ctx` or `num_batch` reloads the model" (`docs/commands/cpu-bench.md`).

**Effect.**
* Clients that send slightly different values (8000, 8192, 16384) make the node reload the model whenever two
  such requests alternate.
* The repo has measured what a reload costs: about 55 to 62 s for Qwen2.5-32B on the two-GPU PC, against a 1.2 s
  second answer when the model stays resident (MASTER-TODO, C++ M1 notes).
* Even for small models a reload is seconds, and it evicts everyone's prefix cache (A2 also destroys the benefit
  in section 6).

**The fix: context buckets and context affinity.**
1. **Node.** Round `context_tokens` **up** to a bucket from {2k, 4k, 8k, 16k, 32k, 64k, 128k}. If the model is
   already loaded with a context ≥ the request, reuse that context instead. Ollama's `/api/ps` reports the loaded
   context, and the node already reads `/api/ps`.
   * Never round down, because that would silently truncate a prompt.
   * Cap at the node's policy limit (`Authorize` already checks `ContextTokens`).
2. **Gateway.** Add a small affinity term: prefer a resident runner whose context ≥ the request's bucket, over one
   that would need a reload. This uses the same mechanism as `wAffinity` today, at a finer grain.
3. **Memory.** A bucket costs at most 2x the KV of the exact request, and the exact formula (D2) accounts for it.
   That is far cheaper than a reload.

**Security.** Bucketing happens after validation and only ever raises the context up to the node's policy limit,
so it cannot be used to exceed it (CWE-20, CWE-770).

**Test.** Alternate requests with `num_ctx` 8000 and 8192 against a fake Ollama that counts loads: one load after
the fix, N before it.

## 3. A3: a speed score that compares like with like

**What the code does.**
* `Release` keeps **one** EWMA of tokens per second per node (`scheduler.go:881`), whatever model produced it.
* `scoreLocked` divides by `maxTPS`, the fastest EWMA of any online node (`:556`), again across models.

**Effect.**
* Decode speed scales roughly with `1 / bytes per token` (section 2 of calculations.md): a 1B model decodes about
  20x faster than a 32B model on the same card.
* So a node's speed score reflects *what it was asked to run* more than *how fast it is*, and the 25-point speed
  weight rewards nodes that happened to serve small models.

**The fix: normalise by physics.**
* Record **effective bandwidth** instead of raw tokens per second:

  `B_eff = tok/s × active_bytes_per_token(model)` (GB/s)

  This is the roofline of RT-2 used backwards. It is about the same number whichever model the node ran, because
  it measures the machine.
* Score `speed = wSpeed × B_eff / max(B_eff)`.
* The model's active bytes come from the UMD (ADR-040 proposal) or `model_info`. When those are unknown, fall back
  to keeping the EWMA per (node, model).
* Bonus: `B_eff / spec-sheet bandwidth` is exactly the Auto `eta` from 02, so the scheduler and Auto share one
  number.

**Test.** Two simulated nodes on equal hardware, one serving a 1B and one a 32B model, must get equal speed scores
(they differ by about 20x today).

## 4. A4: letting work overflow to an idle higher tier

**What the code does.**
* `rankLocked` sorts by tier first, then by score (`scheduler.go:612`).
* With `GATEWAY_NODE_MAX_INFLIGHT` at its default 0 (no cap), a request goes to the smallest capable tier whenever
  that tier has any candidate that fits. The node's own busy refusals are the only overflow mechanism.

**Effect.**
* For latency, a queue on an edge node is invisible to the ranking: the `queue` weight (30) reorders only within a
  tier.
* This is the intended "climb" policy for *quality*, but it also decides *waiting time*.

**The fix: an expected-wait spill rule** (the queueing theory of 05).
* For the best candidate in the first tier, estimate the wait as `W ≈ inflight / slots × mean service time`. The
  gateway already keeps `startS` and the tok/s EWMA, and slots come from the advert (or D1).
* If `W` is more than the next tier's best expected time plus a threshold (`GATEWAY_TIER_SPILL_SEC`, default
  **off**), take the next tier.
* This keeps today's behaviour by default. With the setting on, it turns the tier ladder into a
  latency-aware ladder, which is the "repetitive up/down" idea of 08 applied to load instead of difficulty.

**Security.** Trust filtering still happens first, so a spill never crosses a trust floor (NIST AC-4).

## 5. A5: the scheduler's serial section

**What the code does.** For every request, `rankLocked` does the following while holding the registry mutex:

1. it walks all nodes;
2. it builds a `Map` for every **excluded** node (`:599`);
3. it builds a `why` map for every candidate in `scoreLocked`, with about 15 keys and a nested map;
4. it sorts all candidates.

`CandidatesKV` then throws away the `excluded` list.

**Effect.**
* The cost grows with N, and all of it is inside `r.mu`, which also guards `Release`, heartbeats (`SetLoaded`) and
  sweeps.
* At today's sizes it is probably small. At 1,024 attached nodes (`maxAttachedPeers`) it becomes the gateway's
  serial section (Amdahl: a serial fraction *s* caps the speed-up at 1/*s*).

**The fix.** These changes are cheap and keep the explanations:
* A fast path with `explain=false` that skips both the `excluded` maps and the `why` maps. It records the five
  score components in a fixed struct and builds the `why` map only for the **chosen** node, when the lease is
  created (`NodeLease.Why`).
* Partial selection (keep the top k = 4 candidates in a small heap) instead of sorting everything.
* Cache `maxTPS` and `minStart` and update them on `Release`, instead of making two extra O(N) scans per request.

**Measure first** (CLAUDE.md). Write a Go benchmark, `BenchmarkRank1024`, with 1,024 synthetic nodes, before and
after. Accept the change only if p99 rank time drops by at least 2x and the explain output is unchanged.

## 6. Prefix affinity: the routing feature the audit says is missing

* **Agent loops resend the whole history every step.** The context pool, the tools list and the project map form a
  long, stable prefix.
* **Ollama reuses its KV cache for a matching prefix** in the same runner. `cpu_bench.py`'s "prefix" call measures
  exactly this.
* **The scheduler does not know about it.** Its affinity term is *model resident* (25 points), not *this
  conversation's prefix resident*. So step 7 of a run can land on a different node from step 6 and re-read
  everything.

calculations.md section 16 shows what a re-read costs (qwen2.5:7b, compute-bound prefill at 40 % of peak):

| Shared prefix | CPU DDR5 | RTX 3060 | RX 7900 XT | RTX 4090 |
|---:|---:|---:|---:|---:|
| 8,192 tokens | 208 s | 12.5 s | 6.0 s | 1.9 s |
| 32,768 tokens | 832 s | 49.9 s | 24.2 s | 7.6 s |

**The design (proposed, scheduler).**
* **Key.**
  * The gateway hashes the request's message prefix in fixed chunks, for example every 1,024 tokens' worth of
    message bytes, chaining like vLLM's block hashes, where each hash covers all the text before it.
  * It keeps the longest-chain key per lease, never the text.
* **Map.** Store (model, prefix key) → node, in an LRU map with a bound (CWE-770). Entries expire with the model's
  residency and node reports.
* **Score.** Add `wPrefix × matched_fraction` (default 20, between affinity and latency), applied only *within* the
  trust-filtered candidates.
* **Spread.** With rendezvous (highest-random-weight) hashing on the prefix key, conversations spread evenly when
  nothing is cached yet, and keep their node afterwards. This is the "power of two choices" of 04 NX-6 with memory.
* **Pairing.** Combined with A2 buckets, the prefix survives because the runner is not reloaded.
* **Privacy.** Only hashes are stored. They are keyed per gateway with a secret salt, so a hash cannot be matched
  across gateways or used to confirm a guessed prompt (CWE-359, CWE-328).

**Test.**
* A replay of a recorded agent run (`agent_runs` events) across 3 fake nodes. Measure the prefix hit rate before
  and after.
* With the fake Ollama charging prefill per token, the total prefill tokens must fall by at least 50 %.

## 7. Smaller items noted

* **A6:** `result_gzip_b64` on every completed event (`executor.go:501`) should be sent only when the gateway asks
  for it. Add a `want_result_copy` flag in `run_inference`, set for non-streamed calls, or have the gateway request
  a resend on a mismatch. Streams cannot use it anyway (`node_attach.go:1627–1629`).
* **A7:** make `setup.sh` write `max_concurrent_jobs` from the same profile value as `OLLAMA_NUM_PARALLEL`, so the
  two cannot drift when D1 raises them.
* **Heartbeat long-poll is already right.** `wait_ms` holds give command latency close to one round trip
  (`node_attach.go:844–893`), so no change is needed there.
* **Token events already batch** (8 tokens / 200 ms). A1 only removes the fixed cap; it keeps the batching.
* **A9: cancellation during prefill.** `Ollama.Stream` hands `inferStream` a `context.Background()`, so the HTTP
  request to Ollama cannot be aborted; the executor's cancel flag is only checked inside the per-chunk callback,
  and no chunk arrives until prefill ends. Fix: create a per-job `context.WithCancel` in the executor, keep the
  cancel function in the job record, call it from `Executor.Cancel` (and on gateway disconnect), and pass the
  context down through `Stream`. Closing the request makes Ollama stop the runner's work for that slot. This also
  matters for `till_solved` and best-of-N (08): losing branches are cancelled as soon as a winner is verified, so
  the saving is real only if cancel reaches prefill. Security: it bounds wasted work from abusive cancel/resubmit
  loops (CWE-400).

## 8. Measurement plan (before any merge)

| Finding | Measurement | Accept when |
|---|---|---|
| A1 | Fake gateway with an injected 100 ms delay; then the PC → a remote VPS gateway | Per-job tok/s ≥ 95 % of the node's local decode rate at 100 ms; hash and count checks pass |
| A2 | Alternating `num_ctx` requests; Ollama `/api/ps` load counter | 1 load instead of N; no truncation (prompt tokens equal) |
| A3 | Two nodes on equal hardware with different model sizes | Equal speed score within 10 % |
| A4 | Erlang-style load replay (`deploy/ollama_replay.py`) with the spill on and off | p95 wait −30 % with the spill on; no trust-floor violations |
| A5 | `BenchmarkRank1024` | p99 −2x; explain output unchanged |
| A9 | Fake Ollama with a 30 s prefill; cancel at 1 s | Upstream request closed within 1 s; slot free within 2 s |
| Prefix | Agent-run replay over 3 nodes | Prefill tokens −50 %; hit rate ≥ 70 % for runs longer than 5 steps |

Results are archived with `scripts/history_test.py`, following the repo rules.
