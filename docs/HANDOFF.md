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

> Continue the work recorded in `docs/HANDOFF.md`. If the branch `arena/ba6119b1-p2p-ai` (pull request #658
> https://github.com/Shatoshinakamoto/P2P-AI/pull/658; Pass 5 was #657, already merged) is not merged into your base yet, fetch it first: `git fetch origin arena/ba6119b1-p2p-ai`, then read its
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

### 2026-12-03: Pass 6, brainstorm deepened (same branch, draft PR #658; Pass 5's #657 is merged)

**State.** Docs and the offline script are finished. No Go code was changed, because there is no Go toolchain in
the sandbox. This pass added a line-level source audit, new research and a restructure plan. **Open next below is
the current list**; it replaces Pass 5's list, which is kept for history.

**What Pass 6 added:**

| Item | Where |
|---|---|
| Hot-path audit A1–A9 (streaming cap, ctx reload thrash, mixed-model speed score, tier-first sort, serial section, duplicate result, slot coupling, cancel not reaching prefill) and prefix affinity | [brainstorm/09](brainstorm/09-source-audit-hot-path.md) |
| Rotation quantization and rotated KV, MPO compression, operation sets, session migration, EP and model merging | [brainstorm/10](brainstorm/10-quantum-gates-tensor-networks-and-evolution.md) |
| Restructure: registry facade, routing snapshot, package seams, node `jobstream` | [brainstorm/11](brainstorm/11-restructure-registry-snapshot-and-packages.md) |
| `capacity_model.py` commands `stream`, `kvfmt`, `tensor`, `prefix`; calculations.md §13–16; 32/32 tests, `HistoryTest/runs/2026-12-03_225701Z_docs_d48eb1e` | `scripts/`, [calculations.md](brainstorm/calculations.md) |
| Proposed ADR-046 to ADR-049 | [DECISIONS.md](DECISIONS.md) |
| D23–D30, EV-5, EV-6, queue rows 11–15 | [brainstorm/Brainstormed.md](brainstorm/Brainstormed.md) |

**Open next** (current list, in order; the line numbers are at commit e5e7b4e):

1. ☐ **Maintainer:** accept, change or reject ADR-040 to ADR-049.
2. ☐ **ADR-046, node only, the first code to write** (needs Go):
   * A1: one sender goroutine per job (`executor.go:472`, `node.go:140`, `:277`);
   * A9: a per-job context into `Ollama.Stream` (`ollama.go:376`, `:378`), cancelled from `Executor.Cancel`;
   * A6: the result copy only on request.

   Prefer the single `jobstream` type of page 11 R-4. Test against a fake gateway with 100 ms delay (page 09 §8).
3. ☐ **A2, ctx buckets** (`node_attach.go:1336` → `ollama.go:360`), then gateway ctx affinity.
4. ☐ **Experiment 1 (D2):** node-reported `kv_bytes_per_token`; also D28 `q8_0` KV with that accounting.
5. ☐ **Experiment 2 (D1):** `cpu_bench.py --parallel` sweep; A7 couples `max_concurrent_jobs` to
   `OLLAMA_NUM_PARALLEL` in `setup.sh`.
6. ☐ **`BenchmarkRank1024`**, then ADR-049 R-1 (registry facade with a CI grep guard on `.Reg.mu`) and R-2
   (snapshot).
7. ☐ **ADR-047 and ADR-048** (`B_eff` score, tier spill, prefix affinity), after trace replays.
8. ☐ **RS-1 / R-3 (public package seams)**, then RS-2 in P2P-AI-Private. RS-2 is blocked on repository access.
9. ☐ **Experiment 3 (D6 `eta` probe)** and the remaining queue: D9, D14, D17, D22, D19, EV-1, EV-5, D4.
10. ☐ **RS-5:** history and secrets scan before going public.
11. ☐ **Merge PR #658 into `main`.** (✅ PR #657, Pass 5, was merged as `cd7848b8`.)

### 2026-12-03: Pass 5 deep-research brainstorm (branch `arena/ba6119b1-p2p-ai`, draft PR #657)

**State.** Docs and one offline script are finished. No Go code was changed, because the sandbox has no Go
toolchain. Nothing designed here is built.

**What exists:**

| Item | Where | Evidence |
|---|---|---|
| Brainstorm index: ideas D1–D22, EV-1 to EV-4, experiment queue | [brainstorm/Brainstormed.md](brainstorm/Brainstormed.md) | — |
| Topic pages 01–08: runtime math, Auto, agents, NEXUS routing, auto-clustering, repo split, tool-only nodes and sync, private frontend and routing studio | [brainstorm/](brainstorm/) | — |
| Capacity model and generated numbers | `scripts/capacity_model.py`, [brainstorm/calculations.md](brainstorm/calculations.md), [command page](commands/capacity-model.md) | 27/27, `HistoryTest/runs/2026-12-03_222809Z_docs_ddb6783` |
| Proposed ADR-040 to ADR-045 (all **Proposed**) | [DECISIONS.md](DECISIONS.md) | — |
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

**Open next at the end of Pass 5** (superseded by the Pass 6 list above):

1. ☐ **Maintainer:** accept, change or reject ADR-040 to ADR-045. Each item below that depends on an ADR waits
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
