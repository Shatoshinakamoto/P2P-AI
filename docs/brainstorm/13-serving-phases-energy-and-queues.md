# 13 · Serving phases, energy and queues: what an agent step really costs

<!--
  Purpose: Pass 9 of the brainstorm. It builds the two node findings that page 09 rated the cheapest and largest
  (A1 the streaming cap, A9 cancel during prefill) and measures them. It then looks at an agent step as two phases,
  prefill and decode, which react differently to every speed-up. Topics: prefix cache versus speculative decoding
  (Amdahl), prefill/decode disaggregation over real links, Mamba state migration, queueing with variable job sizes,
  sketches for prefix affinity, energy per token (Horowitz, Landauer), Hedge for engine choice, and a heartbeat check
  (Kuramoto). New decision rows D35 to D44 in Brainstormed.md. Numbers come from calculations.md sections 18 to 23,
  which scripts/capacity_model.py generates.
  Part of the Brainstormed.md notebook.
  Trust boundaries touched: the node → gateway event channel (/v1/node/events body limit), the node → backend
  request lifetime (cancel), and proposals for node-advertised hints (Bloom filters), which the gateway must treat as
  untrusted.
  Status: A1, A9 and the event body floor are BUILT and tested (ADR-053). Everything else on this page is proposed or
  a research target, labelled per row.
-->

**Status:** Pass 9, 2026-12-04. §1 is built, tested and recorded in HistoryTest. §2 to §8 are proposals backed by
arithmetic and published measurements. The labels follow [Brainstormed.md § Evidence labels](Brainstormed.md#evidence-labels).

## 1. Built: the streaming cap and cancel during prefill (A1, A9, ADR-053)

Page 09 found two node defects with file and line numbers. Both are now fixed in the Go reference node.

**A1, the streaming cap.** The stream callback used to make a synchronous `POST /v1/node/events` every 8 tokens, so
a job could stream at most `8 / round trip` tokens per second (calculations.md §13). Now
[`executor_sender.go`](../../P2P-AI-Nodes/Go/internal/node/executor_sender.go) runs one sender goroutine per job:
- The callback queues tokens and returns at once.
- The sender sends the first token on its own, which keeps time to first token unchanged.
- After that it sends everything that accumulated while the previous POST was in flight. The batch size therefore
  tracks `decode rate × round trip` by itself.

Bounds and ordering:
- One event carries at most 512 tokens and at most 16 KiB of JSON-encoded text. `encodedLen` is an upper bound on
  that size, counting 6 bytes for any byte Go might `\u`-escape.
- A tool call ends the batch before it, so order is kept.
- With a gateway on the same machine (round trip ≈ 0), fewer than 8 tokens wait at most 25 ms for company.
  Without that, such a gateway would get one POST per token.

| Test (mock gateway, 100 ms per event, 200 tokens decoded in 1 s) | Before | After |
|---|---:|---:|
| Wall time to the last token | 2.55 s | **1.21 s** |
| Token events | 25 (8 tokens each) | 12 (16.7 tokens each) |
| Delivered rate | 78 tok/s | **165 tok/s** (2.1x) |
| Local gateway (round trip 0), 300 tokens | 38 events | 39 events |
| Time to first token | first event | first event (sent alone) |

`result_sha256` and `token_events` are unchanged, because batching only changes how the same text is cut into events.
Mutation check: putting back the old executor makes `TestStreamRateNotCappedByRoundTrip` fail (2.55 s).

**A9, cancel reaches prefill.** `Ollama.Stream` used to call `inferStream(context.Background(), …)`. A cancel was seen
only at the next chunk, so a cancelled 32k-token prompt kept the GPU busy for its whole prefill: 49.9 s on an RTX 3060
and 832 s on a DDR5 CPU (calculations.md §16). The fix:
- Each job now owns a context.
- `Cancel` and `Shutdown` call `job.stopLocked`, which cancels that context. `Ollama.StreamCtx` and the NEXUS
  backend close the HTTP request at once.
- A backend that fails because the caller cancelled is not marked down (`nexus_backend.go`).

`TestCancelReachesPrefill` uses a 30 s fake prefill and returns in 0.20 s. Mutation check: putting back
`context.Background()` makes it fail at 30.03 s.

One existing test changed its meaning. `TestShutdownAbandonsJobsStuckInOllama` expected a job in prefill to be
*abandoned* at shutdown. That job is now stopped inside the grace period, and the node reports itself drained. The
test is now `TestShutdownStopsJobsStuckInOllama`. NODE-SPEC §11 says the abandon path remains only for a backend that
ignores a closed request.

**Found while building it: the event body limit.** The gateway read `/v1/node/events` with `GATEWAY_MAX_BODY_BYTES`,
which an operator may lower to 1024 for client requests. In such a setup, a 16 KiB batch would be refused with 413.
So would one old 8-token event made of escaped characters, and either case fails the job. The gateway now reads an
authenticated peer's events with `max(GATEWAY_MAX_BODY_BYTES, 64 KiB)`, a fixed bound applied only after session
auth (CWE-770). `TestNodeEventBodyFloor` checks it: a 16 KiB event is accepted at a 2048-byte client limit, and 64 KiB
or more gets 413.

Fewer, larger events also ease a second limit. The gateway's per-job event buffer (`maxJobEvents` 4096, which fails
the job on overflow) now fills about 2x more slowly at 100 ms. The most it can improve is 64x (512 instead of 8 tokens per event), when a
fast node streams to a slow gateway.

| Run (HistoryTest) | Result |
|---|---|
| `2026-12-04_010415Z_node-go_fea64e6` | Go node full suite, pass (12 packages) |
| `2026-12-04_010511Z_gateway-go_fea64e6` | Go gateway full module, pass |
| `2026-12-04_010723Z_capacity-model_fea64e6` | capacity model, 48 tests incl. §18–23, pass |

**Still open:** the same change in the Python, TypeScript, Rust and C++ node ports (NODE-SPEC now says "should"), and
the live PC → VPS run that page 09 §8 asks for.

## 2. An agent step is mostly prefill: cache first, speculate second (D35)

A November 2026 study replayed 22 BFCL multi-turn agent episodes against llama-server: Qwen3-8B Q4_K_M as the
target and Qwen3-0.6B as the draft, 29,854 timed requests. Its findings:
- **Agent steps:** a mean of 4,085 prompt tokens per step against 48 answer tokens. Without a prompt cache, **77 %** of
  each step was prefill.
- **Speculation:** a draft model speeds only decode (by 1.16x on agent steps) and adds its own prefill, so agent steps
  got **slower**: 0.94x, with a 95 % interval of 0.93 to 0.95. On bare tool calls it gave 1.41x and on JSON
  extraction 1.65x.
- **Amdahl fit:** `(P + D) / (P' + D / s)` matched all 29 speculative configurations within 0.011.
- **With the prompt cache on:** 92.8 % of prompt tokens were reused, and 97.8 % after an episode's first step. Base
  steps ran 3.36x faster, and the draft then added a further 1.10x.
- **Draftless n-gram lookup** (`--spec-type ngram-mod`) gave 1.00x on tool calls and JSON and 1.03x on agent steps.
  Agent replies are too short to repeat much.
- **Break-even acceptance** for a draft was 0.43 with the 0.6B draft and 0.60 with a 1B draft.

The same model applied to P2P-AI devices (calculations.md §18, qwen2.5:7b, prefill at 40 % of FP16 peak, decode at
the bandwidth bound):

| Device | Uncached step | Prefill share | + draft | Prefix cache | Cache + draft |
|---|---:|---:|---:|---:|---:|
| DDR5 CPU | 106.4 s | 98 % | 0.90x | 4.88 s (21.8x) | 1.21x more |
| RTX 3060 | 6.87 s | 91 % | 0.94x | 0.78 s (8.8x) | 1.50x more |
| RX 7900 XT | 3.31 s | 91 % | 0.93x | 0.36 s (9.2x) | 1.49x more |
| RTX 4090 | 1.17 s | 80 % | 0.99x | 0.25 s (4.7x) | 1.62x more |

**D35, prefix cache before speculation.** Order the work:
1. **Prefix affinity (D26, ADR-048).** This is the 5–22x lever, and it is what makes the node's KV cache useful.
2. **Speculation, decided per task class by the node.** Ollama has the switch: `draft_num_predict` (`api/types.go:722`
   at `ollama/ollama@e0e7301`). The Modelfile docs say separate drafts default to 4, embedded MTP heads need it set,
   and 0 turns drafting off.

Policy for speculation:
- Draft on (k = 4) for tool-call and JSON classes, and for any step whose prompt is mostly cached.
- Draft off (0) for long uncached steps and for open chat at k ≥ 8. In the study, k = 16 more than halved chat speed.

The gateway's option allow-list (`options.go` `optionKeys`) does **not** forward `draft_num_predict`, and it should
stay that way. Drafting costs the volunteer memory and prefill time, so the volunteer's node decides, never the
client (CWE-20, CWE-400). The node can do this by setting `options.draft_num_predict` on its own `/api/generate` call.

Smallest safe experiment: replay a recorded agent run through one node with drafting on and off, and with prefix
affinity on and off. Compare wall time per step, and check that greedy output is identical. The study found that
output was not always identical; a draft that changes the output fails the gate.

## 3. Disaggregation does not cross the WAN; comparative advantage does (D36, D37, D38)

DistServe (OSDI 2024) and Splitwise (ISCA 2024) run prefill and decode on different GPUs and move the KV cache over
NVLink or InfiniBand.
- **DistServe:** 7.4x more requests, or a 12.6x tighter SLO, than vLLM.
- **Splitwise:** 1.4x the throughput at 20 % lower cost.

Between volunteers the KV cache must cross a real link. Shipping beats recomputing only when the link is faster than
`kv_bytes_per_token × prefill_rate`, a bound that does not depend on prompt length (calculations.md §19):

| Model, device | KV / token | Break-even link | Recompute 4k | Ship 4k at 100 Mbit/s | at 1 GbE | at 10 GbE |
|---|---:|---:|---:|---:|---:|---:|
| qwen2.5:7b, RTX 3060 | 56 KiB | 0.30 Gbit/s | 6.2 s | 18.8 s | 1.9 s | 0.2 s |
| llama3.1:8b, RTX 4090 | 128 KiB | 4.31 Gbit/s | 1.0 s | 42.9 s | 4.3 s | 0.4 s |
| qwen2.5:32b, RX 7900 XT | 256 KiB | 0.67 Gbit/s | 12.9 s | 85.9 s | 8.6 s | 0.9 s |
| hybrid 8B (1 attention block in 8) | 16 KiB | 0.08 Gbit/s | 6.6 s | 5.4 s | 0.5 s | 0.1 s |
| mamba-2.8b recurrent state | 23.8 MiB total, any length | – | – | 2.0 s | 0.2 s | 0.0 s |

This is the repository rule ("no WAN tensor-parallelism claims without measurement") restated as one inequality. On
home links, full-attention KV loses by 3x to 200x.

**D36, phase-aware routing by comparative advantage** (proposed). Even without moving KV, phases can be matched to
machines, because prefill is compute-bound and decode is bandwidth-bound, and devices differ in the two ratios:
- An RTX 4090 prefills 6.6x faster than an RTX 3060 (165 vs 25 TFLOPS).
- It decodes only 2.8x faster (1008 vs 360 GB/s).

By Ricardo's comparative advantage, the 4090 should take the long, uncached, prefill-heavy steps. The 3060 should take
short-prompt, decode-heavy chat, even when the 4090 is faster at both. The gateway already receives what it needs:
`prompt_eval_duration`, `prompt_eval_count` and `eval_duration` in the `completed` event (NODE-SPEC 3.3). An EWMA of
prefill and decode rates per (node, model) gives a predicted step time:

`T = uncached_tokens / prefill_rate + expected_answer / decode_rate`

Placement could then minimise the predicted time across the batch instead of using one speed score. With n queued
jobs and m nodes this is an assignment problem. Hungarian is O(n³), about 0.3 M steps at n = 64, which is negligible.
A greedy pass by ratio gets most of the gain. This refines D25 (ADR-047, bandwidth-normalised score) into two
scores.

Guardrails:
- Timings are node-reported, so they stay clamped and are used as hints.
- The trust floor and the tool-safety filter apply first.

**D37, LAN disaggregation for one owner's machines** (research target). The break-even table shows that 10 GbE wins
everywhere and 1 GbE wins for the 7B model on a 3060. A gateway-local cluster on one LAN (ADR-039 multi-upstream,
the maintainer's PC plus a second box) could prefill on the fast GPU and decode on the other. This needs a KV
export/import path that Ollama does not expose: llama-server's slot save/restore, or NEXUS. Measure it first.

**D38, recurrent-state session migration** (research target). A Mamba-style model keeps a fixed state: 23.8 MiB for
mamba-2.8b (64 layers × 5120 × (16 + 3) floats), whatever the context length. A transformer's KV for the same session
grows by 56–256 KiB per token. Moving a long agent session to another volunteer therefore costs 2 s at 100 Mbit/s,
at 1k or 1M tokens alike. NEXUS's hybrid support (Jamba-style ratios in `capacity_model.py`) makes this the one form
of cross-node state movement that home links can afford. Its natural use is failover of a long session when its
node leaves.

## 4. Queues: answer length is the variance that hurts (D39)

Answer length varies far more than prompt length. Mean waiting grows with the size variance, not just with the load.
Pollaczek–Khinchine for one slot: `W = λ E[S²] / (2 (1 − ρ))`. Kingman's G/G/1 form gives
`ρ/(1−ρ) · (c_a² + c_s²)/2 · E[S]`. Both are in calculations.md §20, with E[S] = 4 s:

| Load ρ | Equal sizes | Exponential sizes | 90 % short (1 s) / 10 % long (31 s) |
|---:|---:|---:|---:|
| 0.5 | 2.0 s | 4.0 s | 12.1 s |
| 0.8 | 8.0 s | 16.0 s | **48.5 s** |
| 0.9 | 18.0 s | 36.0 s | 109.1 s |

The same 90/10 mix with short jobs served first (Cobham's non-preemptive priority formula):
- At ρ 0.8, short jobs wait **11.8 s** instead of 48.5 s.
- Long jobs wait 59.1 s instead of 48.5 s.
- The mean over all jobs is 16.6 s.

The unit test checks Kleinrock's conservation law, which says the load-weighted wait is the same for any
non-preemptive order. The gain comes from reordering, not from new capacity.

**D39, short-job lanes** (proposed). There are two places to apply this:
1. **In the node.** The per-upstream queue in `scheduler.go` is FIFO, bounded by `queue_depth` ≤ 16 and
   `queue_wait_s`. Ordering it by predicted size gives the Cobham result. `queue_wait_s` already bounds starvation:
   a long job still starts or is refused within its wait, and the gateway then sends it elsewhere.
2. **At the gateway.** It has no queue; it refuses fast and fails over. Here a lane means preferring separate nodes
   for predicted-long jobs (`num_predict` near the cap, a long-context class or an agent run). Long answers then do
   not sit in front of chat on the same slot.

The predicted size comes from data the gateway already has: `num_predict` after `capOutput`, prompt tokens, and the
task class from D33. Gate: chat p95 improves and long-job p95 worsens by at most 25 %.

## 5. Sketches: prefix affinity without central state (D40, D41)

ADR-048's prefix affinity needs to know which node holds which prefix. Keeping exact per-node prefix tables in the
gateway works, but costs memory per node and grows with traffic. Sketches give fixed memory with known error
(calculations.md §21):

| Sketch | Use | Size |
|---|---|---:|
| Bloom filter, n 1024, 1 % false positive, k 7 | node advertises the prefixes in its KV cache | 1.20 KiB |
| Count-Min, ε 0.001, δ 0.01 (2719 × 5) | gateway finds hot prefixes and heavy clients | 53 KiB |
| HyperLogLog, m 2¹², 1.6 % error | distinct clients or prompts per model per hour | 3 KiB |

**D40, Bloom-filter prefix adverts** (proposed). The node puts a 1.2 KiB Bloom filter of its cached prefix-chain
hashes in its heartbeat capabilities. The gateway scores affinity by testing the request's own chain hashes against
it, and keeps no state for it.

Security of the filter:
- **Keyed hashes.** The chain hashes are HMAC-keyed with a per-gateway key that the gateway hands out at session
  start. A filter cannot be dictionary-tested by anyone else, and it carries no prompt text (CWE-200).
- **Hint only.** The filter is untrusted: it can only add `wPrefix`, never bypass the trust floor.
- **Checked against outcomes.** A node that claims every prefix (a filter full of ones) attracts traffic. The gateway
  can catch it, because `prompt_eval_count` should be small after a claimed hit. Repeated "hit claimed, full prefill
  measured" lowers that node's affinity weight to zero.
- **Small cost of error.** A 1 % false positive costs one ordinary prefill.

Open check before relying on it: confirm that Ollama's `prompt_eval_count` excludes reused tokens in the deployed
version.

**D41, Count-Min and HyperLogLog at the gateway** (proposed). Hot-prefix detection decides which prefixes deserve
affinity at all, and HyperLogLog gives "distinct users per model" for the dashboard. Both fit in under 64 KiB, and
neither stores raw prompts. Windows rotate: two sketches, swapped hourly. These are routing statistics, not security
counters, so rotation does not conflict with D32's "evict or refuse, never clear" rule for security state.

## 6. Energy per token: the thermodynamics, with numbers (D43)

The earlier thermodynamics material (§8 of Brainstormed.md) now gets units. Horowitz's ISSCC 2014 table (45 nm):
- 32-bit integer add: 0.1 pJ.
- FP32 multiply: 3.7 pJ.
- 32-bit DRAM read: 640 pJ, which is 20 pJ per bit and about 6,400 integer adds.

Decode reads every active weight once per step, so weight traffic sets the energy floor, and batching divides it by
the batch size (calculations.md §22):

| Model (Q4_K_M) | DRAM read energy per token, batch 1 | Batch 8 | Batch 32 | Landauer floor, same bits |
|---|---:|---:|---:|---:|
| llama3.2:3b | 0.31 J | 0.039 J | 0.010 J | 4.5e-11 J |
| qwen2.5:7b | 0.74 J | 0.092 J | 0.023 J | 1.1e-10 J |
| qwen3:30b-a3b (3.3B active) | 0.32 J | 0.040 J | 0.010 J | 4.6e-11 J |
| qwen2.5:32b | 3.15 J | 0.394 J | 0.099 J | 4.5e-10 J |

Readings:
- **Landauer is not the limit.** `k T ln 2` = 2.87e-21 J per erased bit at 300 K, about 10⁹ below the weight-traffic
  cost, so physics leaves huge room. The lever is moving fewer bytes per token. Batching, MoE (the 30B-A3B row costs
  the same as the 3B), lower-bit weights (D2, D28) and prefix caches (which skip whole prefills) all do this.
- **Same levers as throughput.** That is why "energy-aware routing" mostly needs the same scheduling P2P-AI already
  wants for throughput.
- **These are 45 nm figures.** Modern GDDR6 and HBM cost several times less per bit, so read the table for its
  ratios, not as absolute joules.

**D43, joules per token as a measured, optional metric** (proposed, measure first). A node may report
`energy_j_per_token` from the board's own counter: `nvidia-smi --query-gpu=power.draw`, AMD's `power1_average` in
hwmon, or Intel/AMD RAPL on CPUs. It is averaged over the job and sent in the `completed` event. Rules:
- The value is untrusted, so it is only a tie-breaker and a number on the owner's dashboard. It never feeds credits,
  because it is unverifiable.
- It is off by default. Power readings can fingerprint hardware, so the owner opts in (CWE-359).
- Expected order of magnitude: about 3–4 J/token. For example, an RTX 3060 at 170 W board power streaming 50 tok/s.

## 7. Learning the engine per node: Hedge (D42)

ADR-052's `auto` mode chooses NEXUS or Ollama per request from limits and health. Hedge (multiplicative weights) can
learn which engine is faster on this node for this model, from the node's own measurements, with a worst-case
guarantee. With losses in [0, 1] (for example seconds per token normalised by the slower engine), regret against the
best fixed choice is at most `√(T ln N / 2)` (calculations.md §23):

| Jobs seen | 2 engines | Per job | 4 options (engine × draft on/off) | Per job |
|---:|---:|---:|---:|---:|
| 100 | 5.9 | 5.9 % | 8.3 | 8.3 % |
| 1,000 | 18.6 | 1.9 % | 26.3 | 2.6 % |
| 10,000 | 58.9 | 0.6 % | 83.3 | 0.8 % |

**D42** (proposed). The weights are learned inside `auto` and in the node only. Every choice must already pass the
Pass 8 rules: limits, `tool-calls-out`, and the 503/429 handshake state. Hedge orders the allowed options and never
adds new ones. It needs no model of the node, so it carries over to the four "engine × draft" options of D35. Thompson
sampling gives lower regret in practice, but its guarantees are weaker under the adversarial, shifting load of a
shared PC. Hedge's bound holds even then.

## 8. Checked and nothing to fix: heartbeat synchronisation (Kuramoto)

Coupled oscillators fall into step: the Kuramoto model. Heartbeats would do the same if many nodes reconnected at
the same instant after a gateway restart and then kept a fixed interval. That would be a thundering herd every
interval. The code avoids it:
- Reconnects use jittered exponential backoff (`node.go`, NODE-SPEC 11).
- In steady state the gateway holds heartbeats as long polls, so each node's phase follows its own command
  traffic.

Nothing is coupling the phases, so nothing synchronises them. No change needed. The check is recorded so a later pass
does not redo it.

## 9. New decision rows

| Id | Idea | Label | Section |
|---|---|---|---|
| D35 | Prefix cache before speculation; node-side `draft_num_predict` per task class (on for tool and JSON or cached steps, off for long uncached steps), never client-controlled | proposed | §2 |
| D36 | Phase-aware routing by comparative advantage: per (node, model) prefill and decode EWMA from existing timings; assign long uncached prompts to high-FLOPS nodes | proposed | §3 |
| D37 | Prefill/decode disaggregation only on a LAN (≥ 1 GbE, break-even 0.08–4.3 Gbit/s) for one owner's machines | research target | §3 |
| D38 | Recurrent-state (Mamba or hybrid) session migration and failover: a fixed 23.8 MiB state moves in 2 s at 100 Mbit/s | research target | §3 |
| D39 | Short-job lanes: size-ordered node queue (bounded by `queue_wait_s`) and long-job node preference at the gateway; at ρ 0.8, short waits 48.5 → 11.8 s | proposed | §4 |
| D40 | Keyed Bloom-filter prefix adverts (1.2 KiB) checked against `prompt_eval_count` | proposed | §5 |
| D41 | Count-Min and HyperLogLog routing statistics at the gateway (< 64 KiB, no raw prompts) | proposed | §5 |
| D42 | Hedge over the allowed engines (and draft on/off) inside `auto`; regret 1.9 % per job after 1,000 jobs | proposed | §7 |
| D43 | Optional, owner-enabled joules-per-token from board counters; tie-breaker and dashboard only | proposed, measure first | §6 |
| D44 | Event batching and prefill cancel in the Python, TypeScript, Rust and C++ ports (NODE-SPEC "should") | proposed | §1 |

## Sources

- DistServe, Zhong et al., OSDI 2024, arXiv 2401.09670. Splitwise, Patel et al., ISCA 2024, arXiv 2311.18677.
  Sarathi-Serve (chunked prefill, stall-free batching), Agrawal et al., OSDI 2024, arXiv 2403.02310.
- Lookahead decoding, Fu et al., ICML 2024, arXiv 2402.02057; llama.cpp `--spec-type` n-gram modes.
- "Speculative Decoding Speeds Tool Calls, Not Agent Loops", Towards Data Science, 2026-11-27 (Qwen3-8B/0.6B,
  llama.cpp build 11960, 29,854 requests, Amdahl fit within 0.011).
- Ollama `draft_num_predict`: `docs/modelfile.mdx` and `api/types.go:722` at commit `e0e7301` (2026-12-03).
- M. Horowitz, "Computing's Energy Problem (and what we can do about it)", ISSCC 2014.
- `state-spaces/mamba-2.8b-hf` `config.json` (n_layer 64, hidden 2560, expand 2, state_size 16, conv_kernel 4).
- Queueing: Pollaczek–Khinchine, Kingman (1961), Cobham (1954), Kleinrock's conservation law. Sketches: Bloom
  (1970), Cormode–Muthukrishnan Count-Min (2005), Flajolet et al. HyperLogLog (2007). Hedge: Freund–Schapire (1997);
  bound as in Cesa-Bianchi and Lugosi, *Prediction, Learning, and Games*, Thm 2.2.
