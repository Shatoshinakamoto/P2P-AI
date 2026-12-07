# Nexus Engine as the network's runtime (plan)

Status: **accepted 2026-12-01, nothing built.** The maintainer answered every choice the same night (section 9): X5
05:08Z (separate workspace tab), X1 05:14Z (Nexus proxy always, native if proven), X2 05:15Z (both: stage worker first,
then Nexus's own swarm protocol, section 3.4), X3 05:16Z (share code, Go sidecars), X4 05:16Z (all four capabilities,
in the order sweep jobs, embeddings and retrieval, councils, shared `.nxu` training). Decision
record: [ADR-038](../DECISIONS.md#adr-038--nexus-engine-preferred-when-found-sliced-split-sessions-p2p-ai-roles-inside-nexus-desktop)
(accepted). This plan **extends** [ADR-033](../DECISIONS.md) and its design
[nexus-engine-integration-design.md](nexus-engine-integration-design.md); it does not redo it. Everything ADR-033
decided (gateway runs tool loops, OS-named toolkits, control APIs owner-local only, the parity gate) still holds.

Requested by Pheonix on 2026-12-01 (shortened): make Nexus Engine fully supported in the P2P-AI network; use Nexus's
dynamic sliced swarm execution **instead of** the Ollama-based distributed runtime **when Nexus is detected**, and keep
the Ollama path working otherwise; use Nexus "where all we can" across the network; and add P2P-AI **gateway and node**
support inside nexus-engine with **every capability the P2P-AI setup desktop app includes**.

## Contents

1. [What exists today (checked 2026-12-01)](#1-what-exists-today-checked-2026-12-01)
2. [Part A: prefer Nexus when a node finds it](#2-part-a-prefer-nexus-when-a-node-finds-it)
3. [Part B: Nexus sliced execution for split models](#3-part-b-nexus-sliced-execution-for-split-models)
4. [Part C: Nexus capabilities across the network](#4-part-c-nexus-capabilities-across-the-network)
5. [Part D: P2P-AI gateway and node inside Nexus Engine](#5-part-d-p2p-ai-gateway-and-node-inside-nexus-engine)
6. [Part E: advert fields in the IDE, TandemForge and Nexus parsers](#6-part-e-advert-fields-in-the-ide-tandemforge-and-nexus-parsers)
7. [How it is secure](#7-how-it-is-secure)
8. [Phases](#8-phases)
9. [Decisions for the maintainer](#9-decisions-for-the-maintainer)
10. [Dependencies, limitations, troubleshooting, test evidence](#10-dependencies-limitations-troubleshooting-test-evidence)
11. [Credits and citation](#11-credits-and-citation)

## 1. What exists today (checked 2026-12-01)

Checked on P2P-AI `main` e655253f and nexus-engine `main` f33bcbd.

### 1.1 P2P-AI's distributed path ("the Ollama distributed runtime")

| Piece | What it does |
|---|---|
| Distributed tier | Chat requests marked `distributed` go to ordinary Ollama-backed Go nodes ([gateway-plan-signing.md](gateway-plan-signing.md), section "Not in the live path yet"). |
| Split sessions (S5) | `GATEWAY_SHARDED_PIPELINES_FILE` lists split models; the gateway signs a fresh single-use plan per request and sends it to `p2pshard` (head node), which runs the C++ `p2p_stage_head`; the tail is `p2p_stage_worker` over mutual TLS ([split-sessions.md](split-sessions.md)). Weights are GGUF files, usually Ollama's own blobs. Resident head since PR 630. |
| Local split helper | `p2psplit` + `compose.split.yml` + desktop **Split** page split one model across two GPUs of one computer. |
| C++ stage runtime | `P2P-AI-Distributed/CPP`: `P2PG` frames, `P2PGPU-PLAN-V1` plans, Vulkan backend, Qwen3 dense and MoE. Remaining work: 1-vs-2 GPU benchmark, two machines (S4), ROCm/CUDA builds. |

### 1.2 What Nexus Engine's "dynamic sliced swarm" really is

Nexus has several pieces with "slice" or "swarm" in the name. Only some of them run a model:

| Nexus piece | Runs a model? | Network? | Use for P2P-AI |
|---|---|---|---|
| Fourth Mode slice swarm, `DistributedSwarmCoordinator`, `/v1/nexus/distributed/*`, `/v1/nexus/slices/configure` | No: plans slice counts from parameter counts (2.25 bits per weight assumed), opens no weight file | No: in-process | Planning view only |
| `P2pSweepPeer` registry, `/v1/nexus/distributed/sweep/plan` | No: computes disjoint batches and a speed-up number | Peers are typed in, nothing is sent to them | Could be fed by the gateway's node list (Part C) |
| Rubik's Cube runtime RCR-1 (`cube.rs`, `forward_token_layers`) | **Yes**: cuts a loaded model into contiguous layer slices; a batch's residual stream moves slice to slice, bit-identical to the whole pass | No: one process | **The right primitive for a Nexus stage worker** (Part B) |
| Big-model slicing (`nexus-ollama big_model.rs`) | Loads, hashes and decodes slices under a RAM budget, re-slices when memory drops; **no forward pass** | No | Dynamic slice sizing from measured memory (Part B, phase E8) |
| Serving runtime: row-sharded matvec, paged KV, batching, speculative decoding | Yes | No: threads in one process | Faster single-node answers |
| Sweep modes (`sweep_exec.rs`) | Yes: runs a native model over slices of a huge text until answered / N cycles / incremental | No | Long-context jobs on the network (Part C) |
| P2P-AI profile (`--profile p2p-ai`, crate `nexus-p2p-profile`) | Yes (proxy and runtime) | Token-gated HTTP for a P2P-AI node | **Built 2026-11-24** (ADR-033 phase N1 done in nexus-engine) |
| P2P-AI node core port (`node_core.rs`) | n/a | Verifies adverts, `.p2pjoin`, `options.json`, `P2PG` plans in Rust | Exists; its advert parser refuses the new `offers` and `tls_pin_sha256` fields (Part E) |
| NEXUS Desktop Connections view, `.p2pjoin` helper, Swarm view | n/a | Holds up to 16 gateway links; join file check | Starting point for Part D |

**Plain answer:** Nexus does not yet have a swarm that splits one model across several computers. What it has is a
real layer-slice executor in one process (RCR-1), memory-driven dynamic slicing of weights (big-model), and planners.
So "use Nexus's sliced swarm instead of the Ollama distributed runtime" means building one new thing: a **Nexus stage
worker** that runs a range of layer slices and speaks P2P-AI's signed-plan protocol. The gateway, plans, mutual TLS,
`p2pshard`, `p2psplit` and the desktop Split page stay; only the engine under them changes. Nexus's own porting plan
already names this step ("Phase C: Unified P2P sliced execution and P2PG wire convergence",
`nexus-engine/docs/architecture/p2p-ai-porting-and-orchestration-plan.md`).

### 1.3 Nexus native runtime readiness

The native runtime failed 77 of 156 real-model checks on 2026-11-21 and the parity gate (ADR-033 N8) has not passed
for any model yet. Nexus is moving fast (15 HistoryTest runs on 2026-12-01 alone), so readiness is checked **per
model** by the gate, not assumed.

## 2. Part A: prefer Nexus when a node finds it

ADR-033 phase N2 planned a Go node `backend` setting. This plan adds **auto-detection** and makes Nexus the preferred
engine when it is found, as Pheonix asked.

```mermaid
flowchart TD
  S[Go node start / every 60 s] --> D{Nexus handshake answers?<br/>GET /nexus/p2p/profile with token}
  D -- "no" --> O[backend = ollama]
  D -- "yes, nexus-proxy" --> P[backend = nexus-proxy<br/>in front of the same Ollama]
  D -- "yes, nexus-runtime" --> R{model passed the parity gate?}
  R -- yes --> NR[that model runs natively]
  R -- no --> P
  P --> F{Nexus health fails during work?}
  F -- yes --> O
```

* **Setting:** `backend: auto | ollama | nexus-proxy | nexus-runtime` in the Go node, default `auto`.
  Desktop option "Model engine" (Auto, finds Nexus first / Ollama only / Nexus proxy / Nexus native, experimental),
  with a hover hint. `setup.sh --model-engine`.
* **Where it looks:** only places the owner configured or the fixed local defaults (`127.0.0.1:11435`, `:11436`, and
  the compose service name `nexus` in the bundled setup). Never scans the network (CWE-918).
* **How it knows it is Nexus:** the profile handshake `GET /nexus/p2p/profile` with the bearer token from a file
  (`profile: "p2p-ai"`, `profile_version: 1`). No handshake, no Nexus.
* **Fallback:** Nexus proxy forwards to the same Ollama, so preferring it never loses a model. If Nexus stops
  answering, the node marks it down, switches to Ollama for new requests, and re-checks every 60 s.
* **What the gateway sees:** the capability record gains `backend` (`ollama | nexus-proxy | nexus-runtime`) and
  `nexus: {profile_version, engine_version, features}`; scheduling can prefer Nexus nodes for tool-heavy work (ToolCard
  savings) and lists models the same way.
* **Native runtime:** models that passed the parity gate (ADR-033 N8) run on `nexus-runtime`; the rest stay on the
  proxy. Until a model passes, native answers are labelled experimental and refused for public-network and master work
  (unchanged from ADR-033 N1).

Choice **X1** asks how far "prefer Nexus" goes.

## 3. Part B: Nexus sliced execution for split models

### 3.1 The Nexus stage worker

```mermaid
sequenceDiagram
  participant C as Client
  participant G as Gateway
  participant H as p2pshard (head node)
  participant NH as nexus-runtime stage (head slices)
  participant NT as nexus-runtime stage (tail slices)
  C->>G: chat for split model M
  G->>G: pick engine: nexus if every stage node offers it and M passed, else cpp
  G->>H: signed plan (engine = nexus), HMAC body
  H->>NH: plan + prompt (owner-only temp files)
  NH->>NH: verify plan (pinned gateway key), load own layer slices (RCR-1)
  NH->>NT: mutual TLS P2PG frames, residual stream
  NT-->>NH: logits / next token
  NH-->>H: Ollama-format stream
  H-->>G: answer
```

* **New in nexus-engine:** `nexus-runtime stage --mode serve|once --plan <file>` built on the cube layer slices
  (RCR-1). It verifies `P2PGPU-PLAN-V1` exactly like the C++ worker (shared test vector
  `P2P-AI-Distributed/CPP/protocol/examples/plan-v1.txt`), checks that its own stage tiles `[layer_begin, layer_end)`,
  and exchanges `P2PG` v0.1 frames over mutual TLS 1.3. Same wire, so a Nexus head can even talk to a C++ tail.
* **Model formats:** first GGUF from Ollama blobs (same file the C++ runtime uses, no second copy); `.nexus` / `.nxm`
  later, behind the same plan with a `format` field.
* **Conformance:** on the same GGUF and prompt, the Nexus stage pair must give the same next tokens as the C++ pair and
  as Ollama for 32 tokens greedy (short CPU round, same model as earlier rounds: qwen2.5 0.5B, then the PC 32B).

### 3.2 How the gateway chooses (Nexus first, Ollama/C++ fallback)

* Nodes advertise `stage_engines: ["cpp"]`, `["nexus"]` or both, from what they actually found.
* Each pipeline in the pipelines file gets `engine: auto | nexus | cpp` (default `auto`). `auto` picks `nexus` when
  **every** stage node offers it and the model is on the Nexus pass list, else `cpp`. A Nexus failure before the first
  token retries once with `cpp`; after the first token it fails like today (no silent switch mid-answer).
* The plan carries `engine`, so a head cannot be talked into another engine (it is inside the signature).
  *As built (E5, 2026-12-07):* each head node runs exactly one engine (its own `head.engine`), so there is nothing to
  talk it into, and the plan bytes stay the same for the C++ and NEXUS stages; the gateway's choice is which head node
  gets the request. Only the head is registered with the gateway; tails of either engine work with either head.
* `p2psplit` (one computer, two GPUs) gets the same `--engine auto|nexus|cpp`; the desktop Split page shows which one ran.
* The ordinary `distributed` tier (no split) uses Part A: Nexus-backed nodes first.

### 3.3 Dynamic slicing on the network (later)

Nexus re-derives its slice budget from measured free memory (big-model slicing). The network version: before each
session the gateway asks the stage nodes for free memory and signs a plan with layer boundaries that fit **now**
(re-slice between sessions, never inside one), and more than two stages once S4 (two machines) is proven. Choice
**X2** decides whether this is the path at all.

### 3.4 Nexus's own swarm protocol (X2 answer "A and B", phase E10)

Pheonix chose both ways on 2026-12-01. Order: the stage worker on our signed-plan protocol (E4, E5) comes first,
because it reuses the gateway, plans and mutual TLS that already passed PC runs. Then Nexus gets its own peer-to-peer
swarm protocol (E10), for what layer stages cannot do well: many small slices, MoE expert slices placed on different
nodes, and re-slicing while a long job runs.

* **The gateway hands out the swarm.** A gateway-signed, single-use **swarm grant** names the session, the model
  digest, each peer's node key and slice range, an expiry and a nonce. Peers accept only connections whose mutual TLS
  key is in the grant. No peer list typed by hand, no open discovery between Nexus nodes.
* **Engine choice.** Pipelines get `engine: auto|nexus|nexus-swarm|cpp`; `auto` picks `nexus-swarm` only when every
  peer offers it and the model passed its own conformance run, else `nexus`, else `cpp`.
* **Same bar as the stage protocol.** Strict frame decoder, fuzz targets, size and count caps, per-model conformance
  against Ollama on the same model, no tool execution on peers, trust level of the request respected for every peer.
* **Spec first.** The swarm wire format is written down and reviewed (a short design PR in both repos) before any
  code, because it is a second network protocol to secure.

### 3.5 Later: Nexus users join swarms by themselves (phase E11)

Pheonix's direction on 2026-12-01: NEXUS Engine will get **automatic peering and model sharing**, so a NEXUS Engine
user can join dynamic slice swarms on their own, and NEXUS Engine will use **its own internal public STUN
communication, separate from P2P-AI network communication**. Planned as a later phase after E10:

* **Two separate networks.** NEXUS peering (discovery, STUN, swarm traffic) has its own identity keys, its own STUN
  servers setting and its own ports. It never reuses a P2P-AI node's enrollment, gateway link, relay or tokens, and
  P2P-AI never routes its traffic over NEXUS peering. A computer can be in both; the two only meet where ADR-038
  already joins them (the node's `backend: auto`, the gateway's `engine` choice).
* **Opt-in and visible.** Auto-join is off by default in NEXUS Desktop, with a plain warning about what is shared
  (which models, how much memory and bandwidth), and the Autonomous Resource Governor caps it.
* **Same bar as E10.** Signed membership for every swarm (a peer joins only with a grant from the swarm's coordinator),
  mutual TLS pinned to peer keys, model digests checked before any slice is loaded, no tool execution on peers, a
  written and reviewed protocol before code. Sharing a model also checks its licence flag (NEXUS's
  `unx-license-flag-table`).
* **Open questions for when it starts:** who coordinates a public swarm (any peer, or only peers with a signed
  "coordinator" role), how public NEXUS directories are run, and which STUN servers NEXUS ships by default.

## 4. Part C: Nexus capabilities across the network

Ranked by what runs real models today and helps most. Each is opt-in per gateway and per node, behind the same
ADR-033 rules (inference and read-only info for callers, control only on the owner's machine).

| # | Capability | Network use | State in Nexus | Size |
|---|---|---|---|---|
| C1 | ToolCards + Data Airlock on gateway tool loops | 90-99% fewer prompt tokens for agent runs on Nexus nodes | Built, measured | ADR-033 N4 |
| C2 | Sweep jobs (`sweep_exec`) | New gateway job type "sweep": huge repo or document questions split across Nexus nodes, stop when answered | Runs native models | M |
| C3 | Native embeddings + `nexus-store` retrieval | Context pool builds on Nexus nodes | Built | M |
| C4 | Councils / quorums | One question answered by several models on several nodes, judged by the quorum rules | Presets exist | M |
| C5 | Shared training: `.nxu` updates + robust aggregation | Gateway carries signed `.nxu` files between consenting nodes (Nexus NT-08 "network that fills the inbox") | Aggregator built, transport missing | L |
| C6 | Production jobs: merge, fuse, quantize, LoRA | Batch jobs on volunteer nodes, output digest checked | Native backends built, gated | M |
| C7 | Speculative decoding, paged KV, batching | Faster answers on Nexus nodes, no network change | Built | S |
| C8 | Safeguards presets | Gateway can require a preset (e.g. Strict Airgap) for public-network work | Built | S |

Choice **X4** (answered 2026-12-01): all four, in the order C2, C3, C4, C5, after C1. C6-C8 follow later.

## 5. Part D: P2P-AI gateway and node inside Nexus Engine

Goal: someone who installs **NEXUS Desktop** can be a P2P-AI **node**, **gateway** or **both**, with every capability of
the P2P-AI desktop app. Today that app has 15 pages (Setup, Models, Split, Nodes, Keys, Gateway, Network,
Connectivity, Containers, Activity, Insight, Files, Security, Account, Other) and 60+ setup options in
`deploy/volunteer/options.json` (roles, node roles, engines, sandbox and tool host, STUN, relay, rendezvous, master,
auto-join and pins, Windows VM and Codex jobs, universal sandbox, browser, internet tools, website, accounts,
tracing, split model), plus the bundled compose files.

### 5.1 How (recommended: share, do not copy)

```mermaid
flowchart LR
  subgraph P2P-AI repo
    CORE[P2P-AI-Desktop/core<br/>Rust crate p2p_desktop_core]
    UI[P2P-AI-Desktop/app pages<br/>React]
    BIN[Go p2pnode, gateway,<br/>p2psandbox, p2pshard, p2psplit]
    BUNDLE[deploy/volunteer bundle<br/>options.json + compose]
  end
  subgraph nexus-engine
    ND[NEXUS Desktop<br/>claude-rust + claude-ui]
  end
  CORE -- "git dependency, pinned commit" --> ND
  UI -- "package @p2p-ai/setup-ui, pinned" --> ND
  BIN -- "release binaries, SHA-256 + cosign checked" --> ND
  BUNDLE -- "embedded via the core's bundle.rs" --> ND
```

* **One source of truth.** NEXUS Desktop uses the P2P-AI desktop core crate (options allow-list, argv builder, join
  files, keys, admin, federation, bundle writer, engine detection) and the same React pages as a shared package.
  A new P2P-AI option then shows up in NEXUS Desktop with only a version bump, which is what "full bundled support"
  needs long term. Copying (Nexus's own Phase A "port into `nexus-p2p-core`") drifts the day after.
* **Go only.** The node and gateway stay the Go programs (ADR-031, ADR-034, Pheonix 2026-12-01). NEXUS Desktop runs
  them as sidecars, argument arrays only, owner-only secrets folder. No Rust re-implementation of node or gateway.
* **Nexus wired in by default.** In NEXUS Desktop the node's "Model engine" defaults to the app's own Nexus proxy with
  the P2P-AI profile (token generated on first run, file only), so Part A works with no setup.
* **Pages:** all 15 pages plus the role switch, placed as chosen in X5 (section 5.2). Nexus's existing
  Connections, `.p2pjoin` helper and Swarm view link into it.
* **Existing Rust ports in Nexus** (`node_core.rs`) stay for the proxy's own checks, but replay P2P-AI's shared protocol
  vectors in their tests so they cannot drift (Part E).

Choice **X3** asks between sharing, copying and launching the P2P-AI app from Nexus.

### 5.2 Where the P2P-AI pages sit in NEXUS Desktop (choice X5)

Pheonix asked on 2026-12-01 for "a separate tab page with its own separate menu bar selection" unless building it into
the existing layout works better. Today NEXUS Desktop has one sidebar (`claude-ui/src/layout/nav.ts`) with three
groups (Work, Engine, App) and 16 items. Adding 15 more items to it would double its length.

| Option | What the person sees | Good | Costs |
|---|---|---|---|
| **A. Separate workspace tab (recommended, Pheonix's lean)** | A switch at the top of the window: **NEXUS** / **P2P-AI Network**. Picking P2P-AI Network swaps the whole sidebar for the P2P-AI menu (role switch Node / Both / Gateway at its top, then its 15 pages); the NEXUS menu comes back with one click. Ctrl/⌘ K search covers both. | Each menu stays short; the P2P-AI pages look and order exactly like the P2P-AI desktop app, so help pages and screenshots match; shared pages drop in unchanged | One new top-level switch in the shell |
| B. New group in the existing sidebar | A fourth group "P2P-AI Network" under Engine with the 15 items | Nothing new to learn | Sidebar of about 31 items; role switch has no natural place |
| C. One sidebar item with its own tab bar | "P2P-AI Network" item; the page has a horizontal tab bar across the top for its 15 pages | Sidebar grows by one | 15 tabs do not fit a narrow window (scrolling tab bar); nested navigation |
| D. Separate window | "Open P2P-AI Network" opens a second window with the P2P-AI menu | Fully separate | Two windows to manage; harder on small screens |

With A, the status bar shows the P2P-AI role and whether the node/gateway runs, from either workspace, so the person
never has to switch just to check it.

## 6. Part E: advert fields in the IDE, TandemForge and Nexus parsers

ADR-037 P3c/P4 added the signed advert fields `offers` and `tls_pin_sha256`. Their strict parsers refuse unknown keys,
so today **the IDE, TandemForge and Nexus Engine refuse every advert from a gateway that sets either field**
(confirmed for Nexus: `crates/nexus-p2p-profile/src/node_core.rs` field list has neither). Fix (small, phase E0b):
accept exactly the documented shapes, show "runs tools" and pin the TLS leaf where the client connects, and replay the
shared vectors `advert_offers`, `advert_offers_refused`, `advert_tls_pin`, `advert_tls_pin_refused` in each repo.

## 7. How it is secure

### 7.1 Trust boundaries

1. Node ↔ local Nexus: bearer token from a file, loopback or compose network only (Nexus profile C5).
2. Gateway → stage nodes: signed single-use plans, pinned gateway key, nonce and window (unchanged from S5).
3. Stage ↔ stage: mutual TLS 1.3 with the plan's pinned peer keys, `P2PG` frame checks.
4. NEXUS Desktop ↔ Go sidecars: argument arrays, owner-only secrets folder, loopback status.
5. Shared code and binaries from the P2P-AI repo into nexus-engine: pinned commit / pinned version, SHA-256 and cosign.

### 7.2 Threats (STRIDE) and controls

| Threat | Control | Reference |
|---|---|---|
| A fake "Nexus" on the network gets a node's traffic | Detection only at owner-set or fixed local addresses, plus the token handshake | CWE-918, CWE-306, NIST SC-7 |
| Engine downgrade or swap on a split session | `engine` inside the signed plan; head refuses a mismatch | CWE-345, CWE-347 |
| A stage node runs layers it was not given or reads another stage's data | Stage range checked against the plan; activations only over the plan's mTLS pair | CWE-284, NIST AC-3 |
| Malformed `P2PG` frames or plans crash the Nexus stage worker | Same strict decoder rules and fuzz targets as the C++ runtime; Rust memory safety | CWE-20, CWE-787, NIST SI-10 |
| Memory exhaustion from dynamic slicing | Plans sized from reported free memory with the node's own cap (`--max-model-bytes`), Nexus governor limits | CWE-400, CWE-770 |
| Silent wrong answers from an unproven engine | Per-model parity gate before `auto` picks native/Nexus stages; experimental label otherwise | NIST SI-7 |
| Remote control of someone's Nexus | Control APIs stay owner-local (ADR-033 N7); profile hides them (404) | NIST AC-6 |
| Supply chain: NEXUS Desktop ships stale or tampered P2P-AI parts | Pinned crate commit, pinned package version, binary SHA-256 + cosign check, SBOM per release | SLSA, NIST SP 800-161 |
| Secrets in logs (tokens, enrollment tokens) | Token files only, masked logs (existing desktop core rules) | CWE-532 |

## 8. Phases

| Phase | What | Repository | Depends on |
|---|---|---|---|
| E0a | This plan and ADR-038 | P2P-AI | (this PR) |
| E0b | Advert fields `offers` + `tls_pin_sha256` in the IDE, TandemForge and Nexus parsers, shared vectors | P2P-AI-IDE, TandemForge, nexus-engine | none, can start now |
| E1a | **Built 2026-12-01:** Go node `model_engine: auto\|ollama\|nexus-proxy` with Nexus handshake detection and Ollama fallback; capability record `model_engine` + `nexus`; gateway shows it; container entrypoint variables ([nexus-model-engine.md](nexus-model-engine.md)) | P2P-AI | X1 choice |
| E1b | **Built 2026-12-01:** volunteer overlay `compose.nexus.yml` (ADR-033 N2 extended), `setup.sh --nexus`, desktop checkbox "NEXUS Engine in front of Ollama" (one checkbox instead of a "Model engine" choice) | P2P-AI | E1a |
| E2 | **Built 2026-12-03:** Gateway tool loop on Nexus nodes + real `prompt_eval_count` propagation (`executor.go`, `node_attach.go`), `model_engine` selection (`any\|nexus-proxy\|ollama`) & automatic cluster-tier `nexus-proxy` preference for tool runs, verified with real PC savings (`66.14%`–`81.19%` Step-2 Airlock reduction; `47.34%`–`51.77%` 2-step net reduction on `llama3.2:1b` & `qwen2.5:3b`; runs `2026-12-03_091854Z_gateway-go_960f50e`, `2026-12-03_092239Z_node-go_960f50e`, `2026-12-03_092240Z_nexus-tool-savings_960f50e`; [nexus-tool-loop.md](nexus-tool-loop.md)) | P2P-AI | E1 |
| E3 | **Built 2026-12-02:** parity gate per model (ADR-033 N8) `scripts/nexus_parity_gate.py` (greedy outputs, answers and a tool call against Ollama); pass list `deploy/nexus/parity-pass-list.json` read by the Go node (`nexus_parity_list`, capability `nexus.parity_models`) and the Go gateway (`GATEWAY_NEXUS_PARITY_LIST_FILE`, confirmed models in the admin status); no model on the list yet ([nexus-parity-gate.md](nexus-parity-gate.md)) | P2P-AI (nexus-engine runs the same script) | none |
| E4 | **Built 2026-12-07 (nexus-engine PR 465):** Nexus stage worker `nexus-runtime stage` on RCR-1 slices, `P2PG` v0.1, plan verify, mTLS, fuzz targets, conformance against the C++ pair | nexus-engine | X2 choice |
| E5 | **Built 2026-12-07:** Gateway `engine: auto\|nexus\|cpp` per pipeline (plus `fallback_head_node`; the engine is the head node's setting, so it is not in the plan bytes), node `stage_engines`, `p2pshard` / `p2psplit --engine`, desktop Split page shows engine | P2P-AI | E4 |
| NR-8 | **Built 2026-12-07** (restructure item, after E4): native NEXUS lane in the Go node: `nexus-runtime serve --profile p2p-ai` serves parity-pinned containers as `nexus/<name>` models, lane `nexus-native`, gateway confirms against its own pass list, `/v1/models` `engine` ([nexus-native-lane.md](nexus-native-lane.md)). This is decision X1's "native if proven" for whole models | P2P-AI | E3, E4 |
| E6 | P2P-AI core crate and setup pages shared as packages; NEXUS Desktop "P2P-AI Network" pages placed per X5: node role first | P2P-AI, nexus-engine | X3 and X5 choices |
| E7 | NEXUS Desktop gateway and both roles, all 15 pages, sidecar binaries in the installers | nexus-engine | E6 |
| E8 | Dynamic re-slicing between sessions, more than two stages, two machines (S4) | both | E5 |
| E9 | Part C capabilities after C1, in order: E9a sweep jobs, E9b embeddings and retrieval, E9c councils, E9d shared `.nxu` training (X4). **E9a built 2026-12-07**: gateway `POST /v1/nexus/sweep` ([nexus-sweep-jobs.md](nexus-sweep-jobs.md)). **E9b built 2026-12-07**: `embed` on the native lane (`nexus/` models via the runtime's `/v1/embeddings`), so `/v1/embeddings` and context-pool vector builds run on NEXUS nodes ([nexus-native-lane.md](nexus-native-lane.md)). **E9c built 2026-12-07**: gateway `POST /v1/nexus/council` with real model seats and NEXUS quorum rules ([nexus-councils.md](nexus-councils.md)) | both | E2 |
| E10 | Nexus swarm protocol (section 3.4): spec PR, gateway swarm grants, `nexus-swarm` engine, MoE expert slices across nodes, re-slicing during long jobs | nexus-engine, P2P-AI | E5 |
| E11 | NEXUS automatic peering and model sharing on its own network (own STUN, separate from P2P-AI), opt-in (section 3.5) | nexus-engine | E10 |

Tests run only on Pheonix's PC or in the cloud container, never GitHub Actions. Short CPU rounds with the same model
as earlier rounds; GPU runs need Pheonix's OK.

## 9. Decisions for the maintainer

| # | Question | Recommended | Other options |
|---|---|---|---|
| X1 | When a node finds Nexus, what does it use? | **Answered 2026-12-01: Auto: Nexus proxy for every model (it fronts the same Ollama), native runtime only for models that passed the parity gate** | Native runtime for everything it lists (experimental, may give wrong answers); keep it a manual checkbox (ADR-033 as is) |
| X2 | How should the network split models with Nexus? | **Answered 2026-12-01: both, in order. First a Nexus stage worker on our signed-plan protocol (same gateway, plans, mTLS); C++ stays as fallback** | Nexus's own swarm protocol with peers handed over by the gateway (second protocol to secure); keep C++ only, Nexus only plans |
| X3 | How does Nexus Engine carry the P2P-AI node and gateway? | **Answered 2026-12-01: share code: P2P-AI desktop core crate + setup pages package + Go binaries as sidecars** | Copy and port into Nexus (drifts); NEXUS Desktop starts the P2P-AI desktop app (two apps installed) |
| X4 | Which Nexus capability goes on the network first after tool-loop savings? | **Answered 2026-12-01: all four, in this order: C2 sweep jobs, C3 embeddings and retrieval, C4 councils, C5 shared `.nxu` training.** Recommended was: sweep jobs for huge repos and documents** | Embeddings/retrieval for the context pool; councils across nodes; shared `.nxu` training |
| X5 | Where do the P2P-AI pages sit in NEXUS Desktop? | **Answered 2026-12-01: a separate "P2P-AI Network" workspace tab with its own menu** (section 5.2, option A) | New group in the existing sidebar; one item with its own tab bar; a separate window |

## 10. Dependencies, limitations, troubleshooting, test evidence

**Dependencies.** No new third-party dependency in this plan. Phase E4 should reuse nexus-engine's pinned `rustls`
(and the workspace lockfile scan at build time); E6 adds no new crates, only a pinned git dependency on the P2P-AI
desktop core. CVE checks happen in each build phase.

**Limitations and known risks.**
* No Nexus multi-computer executor exists yet; E4 is real new work (estimated the largest phase), and Nexus's native
  runtime has not passed the parity gate for any model.
* RCR-1 is bit-identical inside Nexus; matching the C++ runtime's numbers exactly is not expected (different kernels),
  so conformance is on greedy tokens, not bytes.
* Sharing React pages between two apps needs both apps on compatible React versions; checked in E6.
* NEXUS Desktop installers grow by the Go binaries (about 30-40 MB).

**Troubleshooting (for when it is built).** Node stays on Ollama: check the token file path and that
`GET /nexus/p2p/profile` answers with the token. Split session uses `cpp`: one stage node lacks `nexus` in
`stage_engines` or the model is not on the pass list.

**Test evidence.** Docs-only change; no test run. Each build phase archives its runs under `HistoryTest/runs/`.

## 11. Credits and citation

Requested by Pheonix on 2026-12-01: "Cite the Nexus-Engine software". **NEXUS Engine** is the sister project at
<https://github.com/Shatoshinakamoto/nexus-engine> (licence MIT OR Apache-2.0, authors "NEXUS Engine Contributors").
Cite it with its `CITATION.cff` (GitHub's "Cite this repository" button there). P2P-AI's [`NOTICE`](../../NOTICE) names it.

| What P2P-AI uses from NEXUS Engine | How | Copied into this repository? | Since |
|---|---|---|---|
| `nexus-proxy` and `nexus-runtime` with `--profile p2p-ai` as a node backend | Over HTTP with a token, a separate program the volunteer installs | No | ADR-033 (2026-11-23), built E1 |
| Nexus stage worker and swarm protocol (planned, E4, E10) | Separate program; wire format shared | No (planned) | ADR-038 |

The other way round, NEXUS Engine copies P2P-AI's shared discovery test vectors (`offers`, `tls_pin_sha256`) into
`crates/nexus-p2p-profile/tests/vectors/` and credits P2P-AI in its `CREDITS.md` (2026-12-01). Every later phase that
copies code, binaries or test data in either direction adds a row here and in the receiving repository's credits.

