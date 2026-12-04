# P2P-AI: living brainstorm and research backlog

<!--
  Purpose: the index and backlog of the 2026-12-03 deep-research brainstorm for P2P-AI. It mirrors the structure of
  nexus-engine's Brainstormed.md (north star, evidence labels, numbered sections, experiment queue, "adding an
  idea"), oriented to the P2P network: gateways, volunteer nodes, clusters, federation, the master and the IDE.
  Trust boundaries: none (planning document). Each idea names the boundary it would touch on its own page.
  Status: brainstorm. Nothing here is built unless its label says "existing". Proposed ADR-040 to ADR-045 (Pass 5)
  ADR-046 to ADR-049 (Pass 6) and ADR-050 to ADR-051 (Pass 7) are recorded in docs/DECISIONS.md as Proposed.
-->

This is a working idea notebook, not a list of implemented or proven features. It records ambitious directions,
testable first steps, open questions and likely failure modes for P2P-AI. It is grounded in an audit of the
current source code: the gateway scheduler, the cluster registry, node model selection, the volunteer setup,
agent runs, missions, the experience store and the context pool. Every number comes from
[calculations.md](calculations.md), which [`scripts/capacity_model.py`](../../scripts/capacity_model.py)
generates; see its [command page](../commands/capacity-model.md). An idea is promoted to the roadmap
([MASTER-TODO](../MASTER-TODO.md)) only after it has an experiment, a resource budget and acceptance criteria.

The deep-dive pages:

| Page | Topic | Idea ids |
|---|---|---|
| [01 Runtime math and throughput](01-runtime-math-and-throughput.md) | Faster tokens and parallel prompts without a second model load; exact KV accounting; smaller resident models; Strassen/AlphaTensor, Gaussian, Pythagorean, Fibonacci; thermodynamics; the assembly line; quantum mimicry; speculative decoding | RT-1 to RT-8 |
| [02 Auto benchmark and recommendation](02-auto-benchmark-and-recommendation.md) | "Auto" for average users; universal recommendation score; knapsack packing; universal model descriptor (UMD) | Proposed ADR-040 |
| [03 Mid-prompt and long-horizon agents](03-mid-prompt-and-long-horizon-agents.md) | Small models on projects beyond the context window; plan → act → verify → reflect → commit; central plan; steering; post-prompt test, debug and search | MP-1 to MP-6 |
| [04 NEXUS integration and engine routing](04-nexus-integration-and-engine-routing.md) | Distinct NEXUS adverts; heavy work to NEXUS, light work to Ollama; dual-engine volunteers; conversion jobs; the multi-OS dev profile | NX-1 to NX-6, proposed ADR-041 |
| [05 Auto-clustering](05-auto-clustering.md) | N Ollama, N NEXUS or N total per cluster, created automatically as volunteers connect | Proposed ADR-042 |
| [06 Repo split and the private master](06-repo-split-private-master.md) | P2P-AI-Private (master gateway and frontend), admin scopes on opted-in gateways, the history scan, the private IDE | RS-0 to RS-7, proposed ADR-043 |
| [07 Tool-only nodes and sync](07-tool-only-nodes-and-sync.md) | Model-less nodes that orchestrate model nodes; one sync fabric for clusters, dev orchestrators, gateways and federations | TN-1 to TN-3, proposed ADR-044 |
| [08 Private frontend and routing studio](08-private-frontend-and-routing-studio.md) | The P2P-AI-Private web app; goals, tasks and roadmaps; routing profiles over every engine combination; till-solved, tiered, climb and up/down ladders | Proposed ADR-045 |
| [09 Source audit of the hot path](09-source-audit-hot-path.md) (Pass 6) | Line-level audit of the stream, ctx, scheduler and cancel paths: the 8-token-per-round-trip streaming cap, `num_ctx` reload thrash, mixed-model speed score, tier-first sort, the scheduler's serial section, duplicate results, cancel not reaching prefill; prefix-affinity routing | A1 to A9, proposed ADR-046 to ADR-048 |
| [10 Quantum gates, tensor networks and evolution](10-quantum-gates-tensor-networks-and-evolution.md) (Pass 6) | Hadamard/rotation quantization (QuaRot, SpinQuant, TurboQuant KV); MPO / tensor-train compression (CompactifAI); universal gate sets → a closed operation set for the UMD; circuits → commit points; teleportation → exact session migration; Pauli syndromes; mutation-only EP for routing FSMs; evolutionary model merging (Sakana) | QG-1 to QG-7, EVO-1, EVO-2 |
| [11 Restructure: registry snapshot and package seams](11-restructure-registry-snapshot-and-packages.md) (Pass 6) | Measured: 143 files and 63k lines in one gateway package, 29 outside uses of the registry lock. A registry facade, a lock-free copy-on-write routing snapshot, package seams along trust lines so P2P-AI-Private depends on the public module, a node `jobstream` type | R-1 to R-4, proposed ADR-049 |
| [12 Private master audit and routing studio](12-private-master-audit-and-routing-studio.md) (Pass 7) | P2P-AI-Private's real code, read from its local mirror: findings P7-S1 to P7-S3 (fixed) and P7-F2 (protocol pin drift, fixed); the evict-or-refuse rule for bounded security maps; the routing studio, built; the yo-yo ladder measured as a Markov chain, which replaces page 08's default with per-class best start; the RS-2 admin-scope plan from the existing admin API | D31 to D34, proposed ADR-050, ADR-051 |
| [13 Serving phases, energy and queues](13-serving-phases-energy-and-queues.md) (Pass 9) | **Built:** A1 per-job token sender (78 → 165 tok/s at 100 ms) and A9 cancel during prefill (30 s → 0.2 s), plus the 64 KiB event body floor. Then prefill vs decode: prefix cache before speculation (Amdahl), KV-shipping break-even, Mamba state migration, short-job lanes (Cobham), Bloom/Count-Min/HLL sketches, joules per token (Horowitz, Landauer), Hedge engine choice, Kuramoto check | D35 to D44, ADR-053 |
| [14 License-aware routing](14-license-aware-routing.md) (Pass 10) | A project's license and a checkbox multi-select of model-license groups decide which models may see its work. Four layers (serving, use, obligations, preferences); restriction bits and one AND per model; every stage of a job must pass; narrow-only policy like `X-P2P-Trust`; license receipts. **Built:** the reference rules, golden tables ([license-matrix.md](license-matrix.md)) and project detection (45/47 licenses named, 0 wrong). Finding L-F1: two shipped 3B candidates are non-commercial | D45 to D55, ADR-054 |
| [calculations.md](calculations.md) | The 23 generated tables every page cites | — |
| [research-sources.md](research-sources.md) | Every source read and what it changed | — |

Credits for the projects whose ideas shaped these designs are in [CREDITS.md](../../CREDITS.md).

## North star

Make a volunteer network of **ordinary machines** serve more people, faster and more reliably, **without new
hardware**. This means three things:

* Get more useful tokens out of every byte of memory bandwidth already present.
* Let small models finish large projects by giving them the right working set, verifiers and a ladder to bigger
  models.
* Make the network configure, cluster and synchronise itself.

Quality is not redefined. Correct answers, verified tool use, security and honest reporting count alongside
tokens per second. The gateway stays a control plane (ADR-001), and nothing claims wide-area tensor parallelism is
practical without a measurement.

## Evidence labels

| Label | Meaning |
|---|---|
| **existing** | In the code today (file named) |
| **accepted** | An accepted ADR, not yet built |
| **prototype** | Code exists on a branch or in a script, not wired into the product |
| **proposed** | Designed on a page here, with an experiment; no code |
| **research target** | Plausible, but needs new models, training or measurements before a design |

## 1. The hard limit and what follows from it

* **Single-stream decode is memory-bound.** Each token reads every active weight once, so the upper bound is
  `tok/s ≤ bandwidth / bytes per token`.
* **Examples** (qwen2.5:7b Q4_K_M, calculations.md section 2): about 19 tok/s on DDR5, 76 on an RTX 3060, 169 on
  an RX 7900 XT and 213 on an RTX 4090.
* Three software levers follow:
  1. **Read fewer bytes per token:** smaller formats, MoE, ternary, hybrid state models.
  2. **Share each read across more streams:** batching on one loaded copy. On a 3060 that gives 76 → 513 → 1,338
     aggregate tok/s at 1, 8 and 32 slots.
  3. **Avoid work:** prefix reuse, fewer prompt tokens, right-sized models and verified early stops.

**Strassen and AlphaTensor do not help decode**, because decode is matrix times vector (section 10 of
calculations.md). Matrix-math ideas matter for prefill, for batching and for the search *methods* those systems
used (RT-4).

## 2. Faster tokens and more models in the same memory (D1–D5)

| Id | Idea | Label | Page |
|---|---|---|---|
| D1 | **Slots before copies:** raise `OLLAMA_NUM_PARALLEL` from the flat 2 in every setup profile to a measured value per device; continuous batching on one copy | proposed (setup.sh, node) | RT-1 |
| D2 | **Exact KV accounting:** the node reports `kv_bytes_per_token` from the model config; the gateway's fixed rule is 0.63x to 4.91x off at 32k depending on the model | proposed (`scheduler.go`, `core.go`) | RT-2 |
| D3 | **Smaller resident models:** q8_0/q4 KV cache, ternary helpers (8 to 9 copies of an 8B in 21.6 GB against 3 at Q4_K_M), MoE, hybrid Mamba with 1/8 of the KV | proposed / research target | RT-3; C5 |
| D4 | **Balanced pipeline stages:** 49:15 instead of 46:18 on the PC's two-GPU split, +15 % aggregate; Kalman speed estimates with an exploration bonus | proposed | RT-6, RT-4 |
| D5 | **Speculative decoding inside one node** (2.95x at α 0.8, k 5) and not across the WAN (0.94x with a 40 ms hop) | proposed | RT-8; corrects B3 |

## 3. Auto: benchmark, recommend, describe (D6–D8)

| Id | Idea | Label | Page |
|---|---|---|---|
| D6 | **Auto:** detect → probe (`eta`) → predict by roofline → score → confirm 60 s → tune by golden-section search → advertise as a capped prior | proposed, ADR-040 | 02 |
| D7 | **Universal recommendation** `U = Q · min(1, T/T_target)^0.5`, plus knapsack packing of several models; picks range from 7B Q4_0 on a 16 GB CPU to qwen3:30b-a3b q8_0 on a 64 GB Mac | proposed | 02 |
| D8 | **UMD:** a signed descriptor across Ollama, GGUF and NEXUS formats, not another weight format | proposed | 02; NX-4 |

## 4. Agents beyond the context window (D9–D12)

| Id | Idea | Label | Page |
|---|---|---|---|
| D9 | **The project as an external tape:** a working-set budget instead of whole-history compression | proposed | MP-1 |
| D10 | **The loop and the central plan:** plan → act → verify → reflect → commit; one central plan per task (FocusQueue-inspired) | proposed (builds on missions, ADR-022) | MP-2, MP-3; A14 |
| D11 | **Steering over the network:** the MPX inject modes relayed through the gateway (ADR-039 Part G) | accepted (relay), proposed (UI) | MP-4 |
| D12 | **Post-prompt test, debug and search:** ERA-style tree search on tools nodes, bisect over loop versions, harness evolution | proposed | MP-5; C3, C4 |

## 5. NEXUS and engine routing (D13–D16)

| Id | Idea | Label | Page |
|---|---|---|---|
| D13 | **Distinct engine classes in adverts:** `ollama`, `nexus-proxy`, `nexus-native`, `nexus-swarm`; NEXUS-only models in the `nexus/` namespace | proposed, ADR-041 | NX-1 |
| D14 | **Heaviness classifier** routes heavy work to NEXUS and light work to Ollama, with hysteresis | proposed | NX-2; C1, C2 |
| D15 | **One volunteer, both engines, one ledger per device** | proposed | NX-3 |
| D16 | **Conversion as a verified network job; the multi-OS dev profile with one project volume** | proposed | NX-4, NX-5 |

## 6. Self-organising network (D17–D19)

| Id | Idea | Label | Page |
|---|---|---|---|
| D17 | **Auto-clustering:** tier × pool × shard, created and merged automatically, with N sized by Erlang C | proposed, ADR-042 | 05 |
| D18 | **Tool-only nodes as orchestrators** under a run grant; the gateway remains the only router | proposed, ADR-044 | TN-1; A1–A5 |
| D19 | **One sync fabric:** Merkle anti-entropy for inventories, content-addressed workspaces, CRDT boards, swarm artifacts | proposed | TN-2, TN-3 |

## 7. Private master, frontend and routing (D20–D22)

| Id | Idea | Label | Page |
|---|---|---|---|
| D20 | **Repo split:** the existing P2P-AI-Private (registry and root-hub deploy since 2026-11-21) consumes the public gateway module and does not fork it; admin scopes `observe`, `propose` and `apply` | proposed, ADR-043 | RS-0 to RS-7 |
| D21 | **The private frontend:** mission control, plan graph, prompt anatomy, compare mode, goals and roadmaps | proposed | 08 |
| D22 | **Routing profiles:** every engine combination; `till_solved`, `ladder_up`, `ladder_updown` and `search` beside today's `climb` and `tiered`. Climbing costs about 1/6 of apex-only | proposed, ADR-045 | 08 |

## 7b. Pass 6: hot path, compression and restructure (D23–D30)

| Id | Idea | Label | Page |
|---|---|---|---|
| D23 | **Adaptive event batching:** one sender goroutine per job, batching whatever accumulated during the last POST, removes the 8-tokens-per-round-trip cap. At 100 ms a 7900 XT streams up to 169 tok/s, not 80 | **built** (Pass 9, ADR-053): mock 100 ms RTT 78 → 165 tok/s (2.1x); event bound 512 tokens / 16 KiB encoded | 09 A1, 13 §1 |
| D24 | **Context buckets and ctx affinity:** round `num_ctx` up to {2k, 4k, 8k, 16k, 32k, 64k, 128k}, reuse a loaded larger ctx, prefer nodes already at that ctx. Avoids 55–62 s reloads | proposed, ADR-046 | 09 A2 |
| D25 | **Bandwidth-normalised speed score** `B_eff = tok/s × active bytes per token`, and an opt-in tier spill | proposed, ADR-047 | 09 A3, A4 |
| D26 | **Prefix-affinity routing:** salted chained prefix hashes, `wPrefix` 20; saves 12.5 s per step of an 8k prefix on an RTX 3060 | proposed, ADR-048 | 09 §6, 10 QG-5 |
| D27 | **Cancel reaches prefill:** per-job context into `Ollama.Stream`; a cancelled 32k prompt frees the slot at once instead of after 49.9 s (3060) | **built** (Pass 9, ADR-053): 30 s fake prefill cancelled in ~0.1 s | 09 A9, 13 §1 |
| D28 | **Rotated low-bit KV:** `q8_0` KV now where parity holds (2.3x slots); a Walsh–Hadamard rotated 3.5-bit KV in NEXUS (5.7x slots at 32k) | proposed (q8_0) / research target (rotated) | 10 QG-1 |
| D29 | **MPO / tensor-train weight compression** in the NEXUS converter, stacked with ternary; a closed operation set in the UMD | research target | 10 QG-2, QG-3 |
| D30 | **Registry facade and copy-on-write routing snapshot**, then package seams so P2P-AI-Private imports the public module | proposed, ADR-049 | 11 |

## 7c. Pass 7: the private master's code (D31–D34)

| Id | Idea | Label | Page |
|---|---|---|---|
| D31 | **Client address only from trusted proxies** in the directory and master registry (port of `client_ip.go`). Per-source counts treat an IPv6 /64 as one source | **built** (P7-S1, P7-S3) | 12 §2 |
| D32 | **Evict or refuse, never clear:** a bounded map of security state must not have a reset button (limiter, Stuns probe pacing, rendezvous budget fixed; Go gateway to audit) | **built** in TS / proposed for Go, ADR-051 | 12 §2 |
| D33 | **Per-class best start replaces the yo-yo default:** `climb` from `bestStart(posteriorP(class), V)`; the yo-yo costs 26.5–43.1 vs 22.5 at V = 0 and only wins with large V and long runs. The previous task's class is a strong feature | proposed, ADR-050 | 12 §4, 08 §4 |
| D34 | **The routing studio** in the private web app: every strategy side by side, best start, rounds, a strict profile schema; no network calls until ADR-045 | **built** (dry run) | 12 §3 |

## 7d. Pass 9: serving phases, energy and queues (D35–D44)

| Id | Idea | Label | Page |
|---|---|---|---|
| D35 | **Prefix cache before speculation:** agent steps are 77–98 % prefill, so a draft model makes uncached steps slower (0.90–0.99x) while the prefix cache gives 5–22x; then the node (never the client) turns Ollama's `draft_num_predict` on for tool/JSON or cached steps (1.2–1.6x more) | proposed | 13 §2 |
| D36 | **Phase-aware routing by comparative advantage:** a 4090 prefills 6.6x and decodes 2.8x faster than a 3060, so long uncached prompts go to high-FLOPS nodes; per (node, model) prefill/decode EWMA from timings the node already sends | proposed | 13 §3 |
| D37 | **Prefill/decode disaggregation on a LAN only:** shipping KV beats recomputing above `kv_bytes × prefill_rate` = 0.08–4.3 Gbit/s; never across home links | research target | 13 §3 |
| D38 | **Recurrent-state session migration and failover** for Mamba/hybrid models (fixed 23.8 MiB, 2 s at 100 Mbit/s) | research target | 13 §3 |
| D39 | **Short-job lanes:** size-ordered node queue (bounded by `queue_wait_s`) and long-job node preference; at ρ 0.8 short jobs wait 11.8 s instead of 48.5 s | proposed | 13 §4 |
| D40 | **Keyed Bloom-filter prefix adverts** (1.2 KiB per heartbeat), verified against `prompt_eval_count` | proposed | 13 §5 |
| D41 | **Count-Min / HyperLogLog routing statistics** at the gateway (< 64 KiB, no raw prompts) | proposed | 13 §5 |
| D42 | **Hedge over allowed engines** (and draft on/off) inside `auto`; regret ≤ 1.9 % per job after 1,000 jobs | proposed | 13 §7 |
| D43 | **Joules per token**, optional and owner-enabled, from board counters; tie-breaker and dashboard only | proposed, measure first | 13 §6 |
| D44 | **A1/A9 in the other node ports** (Python, TypeScript, Rust, C++) | proposed | 13 §1 |

## 7e. Pass 10: license-aware routing (D45–D55)

| Id | Idea | Label | Page |
|---|---|---|---|
| D45 | **License pinned to the digest** in the catalog (`license`, `license_bits`, `training_data`), never to a family name: Qwen2.5 3B is non-commercial while 7B is Apache-2.0 | proposed (P1) | 14 §2 |
| D46 | **Four layers:** serving (`NO_HOST`, `HOST_IS_DIST`), use (`NC`, `DISTILL`), obligations (`ATTRIB`, `NAMING`: reported, never blocking), preferences (strict-open, opt-in) | **built** (reference script) | 14 §2 |
| D47 | **Bits + one AND** instead of a license × license table; a multi-stage job passes only if every stage passes (lattice join) | **built** (reference script) | 14 §4 |
| D48 | **`NO_HOST` models never serve on a shared network** (MNPL §3.2), whatever the request | proposed (P1) | 14 §2 |
| D49 | **Narrow-only policy:** key ∩ project ∩ request, as with `X-P2P-Trust`; 403 `license_conflict` | proposed (P2) | 14 §5 |
| D50 | **Side models and tiered drafts obey the policy** (summary, embed, autopilot assist, failover, federation) | proposed (P2) | 14 §3 |
| D51 | **License receipts:** `X-P2P-Model-License`, `X-P2P-License-Obligations`, and the license id stored with the job | proposed (P1) | 14 §5.4 |
| D52 | **Client-side project detection:** manifests, SPDX headers, then min(word-set, bigram) Dice ≥ 98 with a 2-point margin; only the SPDX id is sent | **built** (script); proposed in clients (P3) | 14 §6 |
| D53 | **Strict-open is a suggestion for copyleft projects, never a default** (it keeps 43 % of models on the reference table) | **built** (defaults) | 14 §8 |
| D54 | **"Usable now" share under the checkboxes;** above ρ' = 1 the gateway refuses instead of queueing | proposed (P3) | 14 §8 |
| D55 | (Pass 9 leftover, A10) **Forward `top_p`, `top_k`, `seed`, `stop` to attached nodes:** `optionKeys` accepts them, but `node_attach.go` maps only `max_tokens`, `temperature`, `context_tokens` | proposed | 14 §11 |

## 8. Quantum and physics, used honestly

RT-5 and RT-7 map physics and quantum ideas onto classical techniques:

| Idea | Classical technique |
|---|---|
| Superposition | Many candidate answers held at once |
| Interference | Score-weighted voting that amplifies agreement |
| Measurement | Verify, then commit |
| Error correction | k-of-n redundancy: 2-of-3 at p = 0.05 gives 0.725 % bad answers |
| Teleportation | Moving a small hybrid-model state between nodes instead of re-reading the prompt |
| Annealing | Temperature schedules in search |
| Entropy | An escalation signal |
| Hadamard / rotation gates (Pass 6) | Rotations that spread outliers before 3–4-bit quantization (QuaRot, SpinQuant, TurboQuant) |
| Entanglement and bond dimension (Pass 6) | Tensor-train / MPO weight compression (CompactifAI); shared-prefix KV |
| Universal gate sets (Pass 6) | A small closed operation set that runtimes advertise |
| Pauli errors and syndromes (Pass 6) | Cheap checks first, the full vote only on failure |
| Teleportation, with numbers (Pass 9) | A mamba-2.8b state is 23.8 MiB at any length (2 s at 100 Mbit/s); a transformer's KV is 56–256 KiB per token and loses to recomputing on home links (D38, [13 §3](13-serving-phases-energy-and-queues.md)) |
| Landauer limit (Pass 9) | `kT ln 2` = 2.87e-21 J per bit, about 10⁹ below the DRAM-read cost of a token's weights (Horowitz): the lever is fewer bytes moved per token (batching, MoE, low-bit, prefix cache), D43 |
| Coupled oscillators, Kuramoto (Pass 9) | Heartbeats could phase-lock after a gateway restart; jittered backoff and held long polls keep them apart (checked, no change) |

None of these claims a quantum speed-up. Classical hardware gets no Grover speed-up. Rotations are exact in full
precision; they help only because the numbers are later quantized ([10](10-quantum-gates-tensor-networks-and-evolution.md)).

## 9. Near-term experiment queue

| Priority | Experiment | Success evidence / guardrail | Status |
|---|---|---|---|
| 1 | D2: node-reported `kv_bytes_per_token` used by the gateway | Placements that fit are no longer refused; no out-of-memory in a 1-hour load test; fallback to today's rule | Proposed |
| 2 | D1: `cpu_bench.py --parallel` sweep 1..8 on the PC | Aggregate within 50–80 % of the roofline table; per-stream ≥ 15 tok/s | Proposed; the tool exists |
| 3 | D6: `eta` probe with three engines on the PC | Predicted vs measured decode within ±20 % for 3 other models; probe ≤ 60 s | Proposed |
| 4 | D9: working-set budget vs `CompressMessages`, qwen2.5:3b, 50-file repo | ≥ 2x tasks finished at an equal token budget | Proposed |
| 5 | D14: heaviness classifier on a replayed mixed trace | ≥ 30 % fewer prompt tokens; chat p50 ≤ +5 %; trust filter first | Proposed |
| 6 | D17: shard algorithm on a simulated 500-event attach/leave trace | Shard sizes within ±2; stable names; off by default | Proposed |
| 7 | D22: ladder_updown vs climb vs apex on the project eval set | Equal or better pass rate at ≤ 30 % of apex cost; budgets enforced | Proposed |
| 8 | D19: CRDT board fuzz (two writers, 1,000 operations) | Identical state in every interleaving | Proposed |
| 9 | EV-1: evolved scheduler weights replayed offline | Lower p95 wait and fewer misroutes than the hand-set weights on a held-out trace; proposal only | Research target |
| 10 | D4: 49:15 split vs 46:18 | +10 % aggregate with 4 sessions; greedy-token parity | Proposed |
| 11 (Pass 6, first) | D23: adaptive event batching against a fake gateway with 100 ms delay | Per-job tok/s ≥ 95 % of local decode; hash and count checks pass | **Done in the mock** (Pass 9: 1.21 s for a 1 s decode, 12 events); live VPS run open |
| 12 | D24: ctx buckets with alternating 8000/8192 requests | 1 load instead of N; prompt tokens unchanged | Proposed |
| 13 | D27: cancel during a 30 s fake prefill | Upstream closed within 1 s | **Done** (Pass 9: 0.20 s test, mutation-checked) |
| 14 | D28: `q8_0` KV with exact accounting on the PC | 2x slots at 8k; parity set unchanged | Proposed |
| 15 | D30: `BenchmarkRank1024` before and after the snapshot | p99 −2x; golden explain identical; `-race` clean | Proposed |
| 16 (Pass 7) | D33: measure per-attempt overhead V and the accuracy of "previous task's class" from `route` records; replay them through `capacity_model.py` section 17 | Per-class best start ≤ best yo-yo on the replay; class accuracy ≥ 0.8 at V ≤ 8 | Proposed |
| 17 (Pass 9) | D35: one recorded agent run through one node, drafting on/off × prefix affinity on/off | Step time per arm; greedy output identical with drafting (else the draft fails the gate); expect cache ≫ draft | Proposed |
| 18 | D39: size-ordered node queue on a replayed mixed trace | Chat p95 better; long-job p95 at most +25 %; no job past `queue_wait_s` | Proposed |
| 19 | D44 / A1 live: the PC → remote VPS gateway with the new sender | Per-job tok/s ≥ 95 % of local decode at the real round trip; hash and count checks pass | Proposed (mock done) |
| 20 (Pass 10) | D52: project detection on 200 public repositories against GitHub's own license API (licensee) | Agreement ≥ 97 % where both name a license; every disagreement is "ask the user", never a wrong id | Proposed |
| 21 | D45/D47 P1: Go table test reproducing license-matrix §2 cell for cell, plus a fake-node test that a refused draft or embedding stage is never contacted | Identical verdicts; zero contacts with refused stages | Proposed |

### Adding an idea

Record: **problem**, **hypothesis**, **smallest safe experiment**, **baseline**, **quality and safety gates**,
**resource metrics**, **known risks**, **status**, the **code it would change** and a link to evidence. Give it the
next D-number here and an id on its page. Keep ambitious ideas visible even when their feasibility is unknown, and
change their label only when the evidence exists.

## 10. Evolve and learn the control plane (EV-1 to EV-6)

The AlphaEvolve, AlphaDev, AlphaTensor and AlphaProof results share one pattern: a generator proposes, a hard
evaluator scores, and only measured winners survive. P2P-AI's control plane has the evaluators already. The
experience store has `route` pass/fail records, the gateway keeps per-request metrics, and `ollama_replay.py` can
replay traces.

| Id | Idea | Evaluator | Label |
|---|---|---|---|
| **EV-1** | **Evolve the scheduler's weights and heuristics** (`wAffinity 25, wHeadroom 10, wQueue 30, wSpeed 25, wHealth 10, wLatency 20` in `scheduler.go`, plus NX-2's `wEngine`). Start with a plain parameter search such as CMA-ES or golden-section per weight, then let an LLM propose code variants of `score()` AlphaEvolve-style | Replay of recorded traces: p95 wait, misroute rate, served quality-weighted tokens; held-out trace for acceptance | research target |
| EV-2 | **Learned model eviction** instead of LRU, by imitation of Belady's optimal policy on traces (google-research `cache_replacement`) | Reload count and cold-start latency in replay | research target |
| EV-3 | **Learned cost model for Auto:** predict tok/s for unmeasured (device, model, format) triples and measure only the top few (AlphaDev's estimator lesson) | Prediction error against Auto confirmations | proposed (follows D6) |
| EV-4 | **Harness evolution:** OO-Harness-style seams (`format_tool_result`, `manage_context`, `verify_before_finish`) proposed from the experience store's anti-patterns | Project eval set pass rate per failure cluster | research target (MP-5) |
| EV-5 (Pass 6) | **Mutation-only evolutionary programming** (Fogel) of the `ladder_updown` finite-state machine and spill thresholds; mixed Gaussian/Cauchy steps with 1/5-rule step sizes | Trace replay: pass rate, p95 wait, cost; held-out trace | research target ([10](10-quantum-gates-tensor-networks-and-evolution.md) EVO-1) |
| EV-6 (Pass 6) | **Evolutionary model merging** (Sakana): opted-in volunteers score merge recipes with forward passes only; recipes travel as digests plus weights | Held-out eval beats both sources; rebuilt digest identical; licence flags | research target ([10](10-quantum-gates-tensor-networks-and-evolution.md) EVO-2) |

**Guardrails, from recursive self-improvement research.**
* All six stay **proposals**. An evolved weight set or code variant becomes a pull request or a signed config
  proposal that a person reviews (ADR-022: autopilot proposals only).
* The evaluator, the replay data and the acceptance thresholds are not editable by the proposer.
* Generated code runs only in the sandbox.
* A variant must win on a held-out trace, not only the trace it was evolved on.

## 11. Known risks

| Risk | Mitigation |
|---|---|
| Roofline numbers read as promises | Every page says upper bound; Auto measures `eta` |
| Self-reported benchmarks inflate | Capped at 2x the best measured node; never raise trust |
| More moving parts (shards, sync, profiles) | Each is off by default and behind a setting; the existing paths stay |
| Private repo drifts from public | Consume the module, do not fork; member-side code stays public |
| Ternary or converted models lose quality | Parity gates; experimental labels; never a silent swap |
| Prompt injection via boards, plans or tool output | Untrusted-notes framing; verifiers; trust floors |
