# Session handoff: in-flight work and how to pick it up

<!--
  Purpose: let a new agent session (in P2P-AI or in P2P-AI-Private) continue earlier work immediately, without the
  earlier chat. Chats are not shared between sessions; this file, the git history and the linked pages are.
  Every session that leaves work in flight adds or updates an entry here and keeps the "Open next" list true.
  Trust boundaries: none (documentation). Never put secrets, tokens, private hostnames or key material here:
  this repository is planned to become public (brainstorm/06 section 5).
-->

**How to use this file.** Start a new session with the prompt in [the next section](#prompt-for-a-new-session). The
agent reads this file, checks the "Open next" list against the repository, picks the first open item that is not
blocked, and updates this file before it ends.

**Rules for every session:**
* Keep each entry short: state, evidence and next steps.
* Detail lives in the linked pages, in [DECISIONS.md](DECISIONS.md), in [MASTER-TODO.md](MASTER-TODO.md) and in
  [`NEXT_TODO.md`](../NEXT_TODO.md).
* Mark an item done only with evidence: a commit, a pull request, or a `HistoryTest/runs/...` id.

## Prompt for a new session

Copy one of these into the new session.

**In P2P-AI:**

> Continue the work recorded in `docs/HANDOFF.md`. If the branch `arena/ba6119b1-p2p-ai` (pull request #657
> https://github.com/Shatoshinakamoto/P2P-AI/pull/657) is not merged into your base yet, fetch it first: `git fetch origin arena/ba6119b1-p2p-ai`, then read its
> files with `git show origin/arena/ba6119b1-p2p-ai:docs/HANDOFF.md`. Check the "Open next" list against the
> repository, tell me what is done and what is next, then do the first unblocked item. Follow CLAUDE.md and
> AI_INSTRUCTIONS.md. Update `docs/HANDOFF.md`, the TODO lists and the CHANGELOG before you finish.

**In P2P-AI-Private** (the agent must also be able to read the public repository):

> Read `docs/HANDOFF.md` and `docs/brainstorm/06-repo-split-private-master.md` and
> `docs/brainstorm/08-private-frontend-and-routing-studio.md` in Shatoshinakamoto/P2P-AI (branch
> `arena/ba6119b1-p2p-ai` if it is not merged). First list what is already in this repository (ADR-032 phase 3:
> registry, root-hub Compose deploy, copied `decentralized/` code). Then plan RS-2: `cmd/master-gateway` on the
> public gateway's extension package, and the admin frontend skeleton. Do not copy member-side code here; it stays
> public (brainstorm/06 section 2). Record progress back in P2P-AI's `docs/HANDOFF.md` through a pull request
> there.

## Entries (newest first)

### 2026-12-05: NEXUS-node restructure NR-1..NR-4 (engine lanes, engine routing, routing modes, auto clusters)

**State.** Built and on `main`, opt-in (off by default). Plan, status of every ask and the next items (NR-5..NR-14):
[restructure/NEXUS-NODES-RESTRUCTURE.md](restructure/NEXUS-NODES-RESTRUCTURE.md). Feature page:
[features/engine-routing-and-auto-clusters.md](features/engine-routing-and-auto-clusters.md).

**Facts a new session needs:** the tier stays `Node.Cluster`; the automatic cluster is the separate label
`Node.Shard`, so tier routing and federation tier names are untouched. Engine routing runs only in the chat path
(`server.go`, after plan() and the hub block); agent runs keep `preferNexusInCluster` until NR-5. The licence thread
owns `internal/licence`, the routing_profile licence lane and model_info; keep out of them.

**Open next:** NR-5 (until-solved and policies on agent runs), NR-6 (shard-aware routing), NR-8 (native lane, PC).

### 2026-12-03: licence selection, auto-detection and licence-based routing (D29/D30, page 12)

**State.** Design only — nothing built, no Go code changed. The page and every index were updated and
the docs bundle was rebuilt.

**What exists:**

| Item | Where | Evidence |
|---|---|---|
| Licence selection, auto-detection and licence-based routing design (D29/D30) | [brainstorm/12-license-selection-and-routing.md](brainstorm/12-license-selection-and-routing.md) | 24 KB, 12 sections |
| Brainstorm index: D1–D30, experiment queue items 14–15 | [brainstorm/Brainstormed.md](brainstorm/Brainstormed.md) §7c and §9 | — |
| Topic pages 01–12 (page 12 is licences) | [brainstorm/](brainstorm/) | — |
| Proposed ADR-046 (selection and detection) and ADR-047 (licence-based routing) | [DECISIONS.md](DECISIONS.md) | — |
| Index, TODO and changelog entries | [README.md](README.md), [MASTER-TODO.md](MASTER-TODO.md), [CHANGELOG.md](CHANGELOG.md) | — |

**Key design points a new session must not lose:** the end user picks accepted licences as checkboxes
per project and per request, and a request may **narrow** the set, never widen it; detection is layered
(signed UMD → NEXUS component record → GGUF/safetensors/Ollama metadata as evidence → licence file
at a commit → `unknown`), and the whole SPDX expression is kept as evidence, so an unmapped part
surfaces as `unknown` rather than silently becoming permissive. Routing emits five outcomes —
`routed`, `licence_denied`, `licence_conflict`, `licence_unknown`, `no_licence_compatible` — and an
incompatible model is never substituted in. The built-in conflict rule mirrors nexus-engine's
UNX-SR-22 (unknown plus a named requirement refuses; both `commercial-allowed` and `non-commercial`
refuses) and is not configurable away per request. `p2p.model_engine` keeps its exact contract, and
`served_model_engine` still exposes only the engine kind, never node names.

**Facts a new session needs:**
* The gateway drops the node's `license` field on purpose (`sanitizeModelInfo` allow-list in
  `P2P-AI-Gateways/Go/internal/gateway/node_model_info.go`, and `api_models.go`'s CWE-200 comment),
  so detection must read the signed UMD or weight metadata, not `/api/show` on the gateway.
* `docs/files/licence-policy.md` is **dependency-only** and was deliberately scoped out of this design;
  do not describe per-model licensing as existing.
* The UMD's `licence` object carries only `spdx` + `redistribution` — exactly the gap page 12 fills.
* `nexus-engine` holds the proven vocabulary and aggregation: `registry/unx-license-flags.json`
  (17 licences, 11 flags) and `nexus_detect::license_aggregate` (most-restrictive union, `unknown`
  never permissive). Reuse it rather than reimplementing; UNX-SR-22 is the reference conflict rule.
* P2P-AI-main is **not a git repository** (`git rev-parse` → "fatal: not a git repository"), so none
  of the above is committed; the owner commits with their own tooling.

**Open next** (in order; ✅ means done, with evidence):

1. ☐ **Maintainer:** accept, change or reject ADR-040 to ADR-047. Each item below that depends on an ADR waits
   for that decision.
2. ☐ **Experiment 14 (D29 / page 12):** run the 17-licence / 11-flag registry and SPDX aggregation in a
   P2P-AI test — every id resolves, an unmapped string becomes `unknown`, `AND` takes the worst part,
   `OR` records the branch chosen. Acceptance: 100 % of registry ids resolve and 100 % of unmapped
   inputs are `unknown`, never a permissive default.
3. ☐ **Experiment 15 (D30 / page 12):** route on a synthetic 20-model set with planted licences
   (permissive, NC, copyleft, unknown, contradictory) and assert that each of the five outcomes fires
   in order and that no incompatible model is ever chosen; the engine filter is untouched.
4. ☐ **Experiment 1 (D2 / RT-2):** node-reported `kv_bytes_per_token`, used by the gateway in place of the
   fixed rule (`scheduler.go`, `core.go`, node capabilities). Needs Go and the PC for the 1-hour load test.

**What exists:**

| Item | Where | Evidence |
|---|---|---|
| Brainstorm index: ideas D1–D30, EV-1 to EV-4, experiment queue | [brainstorm/Brainstormed.md](brainstorm/Brainstormed.md) | — |
| Topic pages 01–12: runtime math, Auto, agents, NEXUS routing, auto-clustering, repo split, tool-only nodes and sync, private frontend and routing studio, terminal and CLI, develop tab, source attribution, licence selection and routing | [brainstorm/](brainstorm/) | — |
| Capacity model and generated numbers | `scripts/capacity_model.py`, [brainstorm/calculations.md](brainstorm/calculations.md), [command page](commands/capacity-model.md) | 27/27, `HistoryTest/runs/2026-12-03_222809Z_docs_ddb6783` |
| Proposed ADR-040 to ADR-047 (all **Proposed**) | [DECISIONS.md](DECISIONS.md) | — |
| Credits (FocusQueue as inspiration only: no licence, no code) | [`CREDITS.md`](../CREDITS.md), pointer in `NOTICE` | — |
| P2P-AI-Private exists (ADR-032 phase 3 merged there 2026-11-21) | [brainstorm/06](brainstorm/06-repo-split-private-master.md) section 1 | Maintainer, 2026-12-03 |

**Facts a new session needs:**
* **No access to P2P-AI-Private yet.** The Arena GitHub integration gets HTTP 403 on it. The maintainer must grant
  the Arena GitHub app access to that repository before an agent can read or push there.
* **One branch per session.** An Arena session works on one branch of one repository. Work in P2P-AI-Private needs
  its own session.
* **Regenerate after script changes.** After any change to `scripts/capacity_model.py`, run
  `python3 -I scripts/capacity_model.py report --out docs/brainstorm/calculations.md`, then
  `python3 -I -m unittest discover -s scripts -p test_capacity_model.py`.
* **Rebuild the bundle after doc changes.** After doc changes, run `python3 scripts/build_docs_bundle.py`, so that
  `DOCUMENTATION.md` stays current (`--check` must pass).
* **Measure before building.** The repo rules apply: every brainstorm number is an upper bound until an experiment
  measures it.

**Open next** (in order; ✅ means done, with evidence):

1. ☐ **Maintainer:** accept, change or reject ADR-040 to ADR-047. Each item below that depends on an ADR waits
   for that decision.
2. ☐ **Experiment 1 (D2 / RT-2):** node-reported `kv_bytes_per_token`, used by the gateway in place of the
   fixed rule (`scheduler.go`, `core.go`, node capabilities). Needs Go and the PC for the 1-hour load test.
3. ☐ **Experiment 2 (D1 / RT-1):** `python3 scripts/cpu_bench.py --parallel N` sweep 1..8 on the PC (the tool
   exists). Change `OLLAMA_NUM_PARALLEL=2` in `deploy/volunteer/setup.sh` only after the sweep is recorded.
4. ☐ **Experiment 3 (D6 / ADR-040):** an `eta` probe with three engines on the PC, where the prediction must be
   within ±20 % of the measurement.
5. ☐ **RS-1 (public):** the gateway extension package (`gateway/ext`) and the `@p2p-ai/ui` package. RS-2 in
   P2P-AI-Private depends on it.
6. ☐ **RS-2 (private):** `cmd/master-gateway` and the admin frontend skeleton in P2P-AI-Private. Blocked on
   repository access and RS-1.
7. ☐ **Remaining experiment queue** (Brainstormed.md section 9): D9, D14, D17, D22, D19, EV-1, D4.
8. ☐ **RS-5:** history and secrets scan before P2P-AI goes public.
9. ☐ **Merge PR #657 (the brainstorm branch) into `main`**, so that new sessions start from it.
