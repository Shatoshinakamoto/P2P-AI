# P2P-AI: living brainstorm and research backlog

<!--
  Purpose: the index and backlog of the 2026-12-03 deep-research brainstorm for P2P-AI. It mirrors the structure of
  nexus-engine's Brainstormed.md (north star, evidence labels, numbered sections, experiment queue, "adding an
  idea"), oriented to the P2P network: gateways, volunteer nodes, clusters, federation, the master and the IDE.
  Trust boundaries: none (planning document). Each idea names the boundary it would touch on its own page.
  Status: brainstorm. Nothing here is built unless its label says "existing". Proposed ADR-040 to ADR-045 are
  recorded in docs/DECISIONS.md as Proposed.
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
| [09 The terminal and the command line](09-terminal-and-cli-chat-app.md) | The text-only chat loop (a Claude Code-style terminal client) and the `p2pai chat` command line, both additive surfaces over the same gateway contract; the sandbox-first rules that make a shell agent safe | Proposed (D23, D24) |
| [10 The develop tab](10-develop-tab.md) | The reserved "develop" tab in the desktop: archive/project/chat display, plan (goals → milestones → tasks → agents) and roadmap, a split brainstorm/research pane, the swarm graph, and credits; an IDE/ADE hybrid kept separate, with the tab as the front door | Proposed (D25, D26) |
| [11 Source attribution and scraping](11-source-attribution-scraping.md) | Where an answer came from: a source record that travels with the answer, the AI-scrape default with optional local scraping, multiple independent sources, and the licence/terms rule that a human approves before anything is shipped | Proposed (D27, D28) |
| [12 Licence selection and routing](12-license-selection-and-routing.md) | The end user accepts licences as checkboxes per project and per request, the network detects what a model is licensed under without guessing, and requests are refused or escalated when a model's licence conflicts with the project's | Proposed (D29, D30) |
| [13 Barebone sandboxed node](13-barebone-sandboxed-node.md) | One sandboxed runner contract with the same security posture on Windows/macOS/Linux; no-egress sandbox; desktop integration | Proposed (page 13) |
| [14 Runtime restructure & cross-repo plan (Pass 6)](14-runtime-restructure-and-cross-repo-plan.md) | Software-only runtime gains (batching/KV/mid-prompt/tool+vision token cuts), assembly-line/queue/math framing, quantum-mimicry as classical analogies only, cross-repo execution matrix, security/source-audit notes | Proposed / planning (2026-12-04) |
| [calculations.md](calculations.md) | The 12 generated tables every page cites | — |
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

## 7b. Interfaces and trust: the text-only surface, the develop window, and where answers come from (D23–D28)

| Id | Idea | Label | Page |
|---|---|---|---|
| D23 | **A terminal chat app:** the read → search → patch → test → verify loop with no window, streaming text and `--json` events for CI, sandbox by default and a fixed command vocabulary | proposed | 09 |
| D24 | **`p2pai chat` as a first-class command line:** the same binary and config as the admin CLI, a user key or session instead of admin scope, exit codes and a final report, one project version per run | proposed | 09 |
| D25 | **The develop tab:** a reserved desktop tab for archive/project/chat display, planning (goals → milestones → tasks → agents, one central plan), a split brainstorm/research pane, the swarm graph and credits; text first, and the same run as the terminal and the IDE | proposed | 10 |
| D26 | **An IDE/ADE hybrid kept as its own app**, launched beside the IDE, with the develop tab as the shared front door: the same gateway client, project records and artifact store, never a second implementation of the loop | proposed | 10 |
| D27 | **One answer, one source list:** a source record (commit not branch, terms at fetch time, who fetched, what was used, the exact attribution text) that travels with the answer, with model knowledge labelled as such | proposed | 11 |
| D28 | **The scraping policy:** AI scraping by default with optional local scraping, many independent origins (a repo and its fork count once), per-project and per-source allow/ask/deny remembered and reversible, and the licence/terms rule that the person who will ship the result approves | proposed | 11 |

## 7c. Licences: what you accept, what a model is, and what the network will not send your work to (D29–D30)

| Id | Idea | Label | Page |
|---|---|---|---|
| D29 | **Licence selection and detection:** the end user chooses which licences they accept as checkboxes per project and per request (a request may narrow, never widen), and the network detects a model's licence from its signed descriptor, NEXUS component record or weight metadata — showing the source and the whole SPDX expression, and answering `unknown` (ask, never guess) when it cannot | proposed | 12 |
| D30 | **Licence-based routing:** before a request is routed, the project's required licences and the accepted set are intersected with the model's flags; an incompatible model is not offered, an unknown one is not routed to a project that requires a named licence, and no compatible model means a recorded `licence_denied` / `licence_conflict` / `licence_unknown` / `no_licence_compatible` outcome rather than a silent fallback to an incompatible model | proposed | 12 |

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

None of these claims a quantum speed-up. Classical hardware gets no Grover speed-up.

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
| 11 | D23: `p2pai chat` on a 50-file repo vs the IDE loop on one seeded bug | Same pass rate; ≥ 30 % fewer tokens; exit code `1` on a failing check with one JSON event per step | Proposed |
| 12 | D27: one question with three real sources, checked by a second person | Every quote matches its record; 100 % of claims carry a source or a `model-knowledge` label | Proposed |
| 13 | D28: 10 pages with terms `allowed` / `disallowed` / `unknown` | Asks on `unknown`, refuses on `disallowed`, never fetches on `denied`; egress log matches | Proposed |
| 14 | D29: the 17-licence / 11-flag registry and SPDX aggregation in a P2P-AI test — every id resolves, an unmapped string becomes `unknown`, `AND` takes the worst part and `OR` records the branch chosen | 100 % of registry ids resolve and 100 % of unmapped inputs are `unknown`, never a permissive default | Proposed |
| 15 | D30: routing on a synthetic 20-model set with planted licences (permissive, NC, copyleft, unknown, contradictory) | Each of `licence_denied`, `licence_conflict`, `licence_unknown` and `no_licence_compatible` fires in order; no incompatible model is ever chosen; the engine filter is untouched | Proposed |

### Adding an idea

Record: **problem**, **hypothesis**, **smallest safe experiment**, **baseline**, **quality and safety gates**,
**resource metrics**, **known risks**, **status**, the **code it would change** and a link to evidence. Give it the
next D-number here and an id on its page. Keep ambitious ideas visible even when their feasibility is unknown, and
change their label only when the evidence exists.

## 10. Evolve and learn the control plane (EV-1 to EV-4)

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

**Guardrails, from recursive self-improvement research.**
* All four stay **proposals**. An evolved weight set or code variant becomes a pull request or a signed config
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
