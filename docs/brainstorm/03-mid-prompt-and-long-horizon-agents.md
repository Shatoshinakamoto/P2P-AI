# 03 · Mid-prompt steering and long-horizon work for small models

<!--
  Purpose: let small, cheap models finish projects far larger than their context window; steer an answer while it
  streams; go back and fix mistakes; test and debug after the prompt ends. Builds on what the gateway (agent runs,
  context pool, experience store, missions) and NEXUS (MPI/MPX, sweeps, cogentic kernel) already have.
  Part of the Brainstormed.md notebook.
  Trust boundaries touched (when built): model output (untrusted, OWASP LLM01/LLM02) -> tool calls in sandboxes;
  signed `inject` commands gateway -> node -> NEXUS; workspace deltas node -> gateway.
  Status: brainstorm 2026-12-03. Labels per row.
-->

## 1. What exists (checked 2026-12-03)

| Piece | Where | What it gives |
|---|---|---|
| Agent runs with approvals and artifacts | `agent_runs*.go` (E1–E3) | Multi-step tool loops on a project; prompts are kept in memory only |
| Tool loops on NEXUS nodes | ADR-038 E2, `nexus-tool-loop.md` | Measured −51.8 % (llama3.2:1b) and −47.3 % (qwen2.5:3b) total tokens over two steps |
| Context pool (lexical BM25) | ADR-020, `context_pool.go` | Search, outline and chunk reads over a project without copying text |
| Experience store | ADR-023 S1, `experience.go` | Recipes, routes and anti-patterns as shapes and counts, never text |
| Missions / Auto Improve | ADR-022 X3, `missions.go` | Background cycles that write proposals only |
| Workspace sync and delta | `node_workspace*.go` | Content-addressed copies on nodes, version-checked commit back |
| NEXUS mid-prompt injection | `mid-prompt-injection.md` | `nexus_inject: true`, then `POST /api/nexus/sessions/{id}/inject`. `native` mode injects at the next step (delta prefill, RCR-4); `restart` mode cancels and re-prompts Ollama |
| NEXUS mid-prompt extensions | `mid-prompt-extensions.md` | MPX-1 `after_answer` (follow-up reuses the KV cache, no re-prefill), MPX-2 `extend_tokens` (+8192 max), MPX-3 `as: context` (update and continue), MPX-6 `boundary` (wait for the end of a sentence, max 32 tokens) |
| NEXUS sweeps | `sweep-modes.md` | `full`, `cycles`, `until_answered` and `incremental` over slices, with `ranked`, `stratified` and `doubling` options |
| NEXUS cogentic kernel CG-01 | `cogentic.rs` | Prover slots, two-stage adversarial verify, verified ledger |
| Gateway relay of `inject` | ADR-039 Part G `routing.nexus` | Accepted; not built |

The pieces exist. What is missing is a **project-scale loop** that uses them together, and a way to run it on small
models spread over many volunteers.

## 2. MP-1 The project as an external tape (beyond the context window)

**Model.** Treat the small model as the read/write head of a Turing machine. The project workspace is the tape,
and the context window is the head's registers. The model never needs the whole project, only a **working set**
chosen for the current step.

**Context budget for an 8k-context model** (proposed defaults, tuned by measurement):

| Slot | Tokens | Source |
|---|---:|---|
| System + rules | 400 | fixed |
| Tools (ToolCards top-k instead of full schemas) | 300 | NEXUS proxy; −95.6 % schema tokens measured in mock |
| Plan and current task (central plan, section 4) | 600 | plan store |
| Repo map: symbols of files near the task | 800 | context pool outline (exists) |
| Working files (exact lines) | 2,500 | context pool chunks, Airlock maps for big tool results |
| Notes carried from earlier steps (`NOTE:` lines, as in sweeps `carry_notes`) | 400 | run memory |
| Answer budget | 3,000 | `num_predict` |

* **Rule.** A step whose working set does not fit is **split** (section 3), never truncated. Today
  `CompressMessages` drops the oldest turns to fit the budget. That is safe for chat, but it loses information a
  long project needs.
* **Hierarchy of summaries.** A summary is a function of the file digest. When the digest changes, the summary is
  rebuilt, so stale summaries cannot mislead.
  * Level 0 is exact lines.
  * Level 1 is a per-file summary: about 2 % of its tokens, built once per file digest by a small model, and
    stored in the context pool's next slice ("model-built summaries", ADR-020).
  * Level 2 is a per-directory summary.
* **Arithmetic.**
  * A 200k-token repository at 2 % is a 4k-token Level-1 map. At 0.2 %, a 400-token Level-2 map fits in every
    prompt.
  * Each step reads at most about 3k tokens of exact code. A 1B to 3B model can therefore work on a codebase 25 to
    50 times its window.
  * This trades tokens for steps. That is the right trade on a network with many small, cheap nodes.

## 3. MP-2 Plan → Act → Verify → Reflect → Commit (the loop)

```mermaid
flowchart LR
  P[Plan<br/>task tree in the central plan] --> A[Act<br/>one step: read working set, propose edits]
  A --> V[Verify<br/>tests, build, linters, schema: deterministic first]
  V -- pass --> C[Commit<br/>workspace delta, version-checked]
  V -- fail --> R[Reflect<br/>error + diff -> note, retry or split]
  R --> A
  R -- 3 fails --> E[Escalate<br/>ladder up, 08]
  C --> P
```

* **Deterministic verifiers first.** This follows AlphaGeometry's neuro-symbolic design: the LLM proposes and a
  symbolic engine checks. A compiler, the tests, a type checker or a JSON schema answer yes or no for free. A model
  judge (a council, ADR-038 C4) is used only when no deterministic check exists.
* **Split rule.** A task that fails three times, or whose working set does not fit, is split into subtasks by the
  planner. This is the classic divide and conquer that lets small models finish big jobs.
* **Escalation.** After the split rule, the task climbs the tier ladder ([08](08-private-frontend-and-routing-studio.md)).
  The expected cost of climbing is about 1/6 of always using the apex model (calculations.md section 6, with
  illustrative probabilities).

## 4. MP-3 A central plan every agent reads (FocusQueue-inspired)

FocusQueue (github.com/haelyra/FocusQueue, credited in [CREDITS.md](../../CREDITS.md)) organises agent work as
**projects → tasks → agents**. In FocusQueue:

* each task has one central plan that every agent reads;
* each agent works in its own git worktree, branch and tmux pane;
* each task keeps a context view with files, evidence and the agent log;
* finishing a task cleans up its worktrees.

The P2P-AI version (proposed):

* **Plan store per project on the gateway.** It holds a goal, a task tree, the what/why/how of each task, its
  status, the agents on it and evidence links. CRDT-merged across gateways and tools nodes
  ([07](07-tool-only-nodes-and-sync.md)).
* **One workspace copy per agent.** This is FocusQueue's worktree idea. Node workspace sync already makes
  content-addressed copies, so a second copy moves only the changed files.
* **Clean finish.** Archive unmerged work, drop the node copies (`workspace_drop` exists), and record a `recipe`
  in the experience store.
* **The UI** is in 08 section 3.

## 5. MP-4 Steering a running answer (mid-prompt, across the network)

The Part G relay (ADR-039, accepted) lets a client steer an answer that is running on a NEXUS node.
`POST /v1/sessions/{id}/inject` on the gateway sends a signed `inject` command to the node, and the node passes it
to its local NEXUS through the profile token. The brainstorm adds **what agents use it for**:

| Situation | MPX mode | Who sends it |
|---|---|---|
| A test failed while the model is still writing the fix | `as: context, when: boundary`: "test X fails with: …" | The tools node's verifier (section 6) |
| The user corrects the direction | `when: now` | The user, from the UI |
| The answer is about to hit `max_tokens` in the middle of a file | `extend_tokens: 2048` | The gateway, when the stream nears the budget and the answer has no stop token yet |
| A follow-up question | `when: after_answer`: zero re-prefill, because the KV cache already holds the answer | The user or the planner |
| A tool result is ready for a parallel branch | `as: context` | The orchestrator |

* **Ollama nodes.** There is no native injection, so `restart` mode is used: cancel, then re-prompt with the partial
  answer. It is labelled, because it costs a re-prefill of the whole conversation. This is one reason the engine
  router in [04](04-nexus-integration-and-engine-routing.md) sends steerable long runs to NEXUS.
* **Cost.**
  * Native injection prefills only the new tokens.
  * Restart prefills everything again: on a 6k-token conversation at a CPU prefill rate of about 60 tok/s
    (measured by `cpu_bench.py`), that is about 100 s, against about 1 s.

## 6. MP-5 After the prompt: test, debug and search (ERA, AlphaEvolve, Cogentic, OO-Harness)

When the first answer fails its tests, the loop becomes a **search**.

* **ERA (google-research/era, Apache-2.0).**
  * Flat UCB Tree Search (FUTS / PUCT) over candidate programs, with `generate_fn(problem, past_solution)` and
    `execute_fn(problem, candidate) → score`.
  * The PUCT choice is `argmax Q(s,a) + c · P(s,a) · sqrt(N(s)) / (1 + N(s,a))`.
  * **P2P-AI mapping.**
    * `generate_fn` is a model call routed by the ladder.
    * `execute_fn` is a sandboxed test run on a **tools node**: ADR-035 universal sandbox, ADR-037 tools role.
    * The score is the fraction of tests passed, plus lint and size terms.
  * Each expansion is an independent job, so a tree of width 8 runs on 8 small nodes at once. This uses the
    network's breadth instead of one big model's depth.
* **AlphaEvolve / OpenEvolve.** An LLM proposes code variants and an evaluator selects among them, keeping an
  island population for diversity. It is the same engine as ERA with a population instead of a tree, and suits
  "improve a passing solution" (speed, size) rather than "make it pass".
* **Cogentic CG-01 (in NEXUS).** Prover slots and a two-stage adversarial verify, with a verified ledger. Use it
  where answers are arguments (design reviews, security findings) rather than programs.
* **AlphaProof.** Proofs are machine-checked in Lean, and test-time RL ran for 2 to 3 days per problem at IMO
  2024. The lesson for P2P-AI is that **a hard verifier makes long searches safe to run unattended**. Without one,
  cap the search.
* **OO-Harness (google-research/cloud-ai-research, arXiv 2610.28380).**
  * It evolves the **harness**, not the model.
  * It clusters failure trajectories, then proposes a subclass that overrides one seam: `system_prompt`,
    `format_tool_result`, `after_tools`, `manage_context`, `verify_before_finish`, and others.
  * It gates each candidate on its cluster, then routes unseen tasks to the right node of the harness tree.
  * **P2P-AI mapping.**
    * The experience store already keeps anti-patterns as shapes.
    * An Auto Improve mission could propose harness overrides for one failure cluster, such as "after a failed
      `run_tests`, re-read the failing file before editing".
    * The proposal is evaluated on recorded runs and applied only when a person accepts it (ADR-022). Its own
      README warns to run the proposer in a sandbox; that applies here too.
* **paper-orchestra (google-research, Apache-2.0).**
  * It splits roles: an outline agent, a literature agent, section writers, a refiner and a plotter, with separate
    writer and reflection models and autoraters.
  * **P2P-AI mapping.** A project "orchestra" puts role-specialised agents on different tiers. Planning and review
    go on big nodes, and section and file work goes on small nodes.

**Go back and fix errors.**
* Each commit from the loop is a workspace version (projects-and-workspaces). When a later test fails, the tools
  node runs a **bisect** over the loop's own versions. That takes O(log n) test runs: 20 versions need at most 5
  runs.
* The bisect finds the version that introduced the failure, and a fix task is queued against that diff.
* The regression test that caught it is kept in the project.

## 7. MP-6 Distribution: who runs what

| Role | Runs on | Why |
|---|---|---|
| Planner / reviewer | Higher tier (14B–32B, or a council) | Needs breadth; few calls |
| Workers (Act) | Lowest tier that passes (1B–8B), many in parallel | Many calls, small working sets |
| Verifier (tests, build) | Tools nodes: sandbox, no model (ADR-037) | Deterministic, isolated; model hosts never get caller rights |
| Orchestrator (the loop, the tree search) | A tools node or the gateway's built-in tools node | Holds state; talks to the gateway only |
| Steering (`inject`) | Gateway → model node (signed) | Gateway stays control plane; no tensor traffic |

## 8. Security

| Threat | Control | Reference |
|---|---|---|
| Model output steers tools outside the project | Sandbox only; workspace tools with approvals for writes; no host execution for strangers (ADR-004, `hostCodeAllowed`) | OWASP LLM01, LLM06; CWE-94 |
| Injection text carries instructions from a tool result | Injected tool results are framed as untrusted data, like today's "Untrusted notes" system message | OWASP LLM01 |
| Runaway search (cost) | Per-run caps: depth, width, wall time, tokens per key per day (as missions do) | CWE-770, NIST SC-5 |
| Harness evolution writes code | Proposals only; evaluated in an isolated sandbox; human accept (ADR-022) | NIST CM-3 |
| Summary poisoning (a stale or malicious summary misleads) | Summaries keyed by file digest; rebuilt on change; marked untrusted | CWE-345 |

## 9. Experiments

| # | Experiment | Success evidence | Guardrail |
|---|---|---|---|
| 1 | MP-1 working-set budget vs `CompressMessages` on a 50-file Python repo, qwen2.5:3b | ≥ 2x tasks finished on the project eval set; fewer "file not found" tool errors | Same token budget per task |
| 2 | MP-5 ERA-style width-4 search on tools nodes vs 4 sequential retries | Higher pass@budget at equal model calls | Sandbox only; depth ≤ 4 |
| 3 | MP-4 `boundary` context injection of a failing test vs restart | ≥ 50 % less prefill on NEXUS; same pass rate | Labelled restart on Ollama |
| 4 | Bisect over loop versions | Finds the first bad version in ≤ ⌈log₂ n⌉ + 1 runs on seeded bugs | Read-only replays |
