# Experimental: Autopilot, Auto Improve and better tool orchestration (design)

Design page for [ADR-022](../DECISIONS.md). **Status 2026-11-10: slices X3 (mission engine core and Auto Improve), X4 (Autopilot in the Go gateway), X5 and X6 (dashboards for Auto Improve) are built; Autopilot dashboards and later slices are design.** Every feature here is experimental,
**off by default**, fails closed, respects the existing approval and trust policy, and has hard usage caps. Requested by
Pheonix on 2026-11-10. Sections 1 to 9 follow the project's feature-page layout; section 10 lists the slices and section 11
the open questions with the recommended answer applied meanwhile.

## 1. Overview

What exists today: a model can work on a project through **agent runs** (`POST /v1/agents/runs`: a bounded loop of model
calls and tool calls, write tools wait for the owner's approval), through **inline tool use** in chat completions
(read tools only), and through the **remote MCP endpoint**. Toolkits are `fs-workspace` (host), `context-pool` (gateway),
`exec-sandbox` and `git` (sandbox; models cannot call them yet). The **context pool** lets a model search a project
larger than its window. What is missing for "the network is fully capable for development workflow tasks":

| Gap | Today | Proposed |
|---|---|---|
| Tools for the whole dev loop | files, search, pool; `run_tests` and git reads exist but are closed to models | T4 `test-runner`, `lang-tools`, `git_commit`; new `repo-map`, `task-board`, `web-fetch`; later an MCP client bridge (section 2.2) |
| Orchestrating many tool calls | one call at a time, no loop control, no per-tool numbers | an **orchestrator** in the gateway: parallel read calls, de-duplication, loop detection, per-tool budgets, small tool menus, a hash-chained **tool ledger** (section 2.1) |
| Finishing a project | a person drives each run | **Autopilot**: a mission that plans, works, runs tests, attaches evidence and stops only when the owner's **acceptance checks** pass (section 2.3) |
| Growing a project | a person brainstorms | **Auto Improve**: a background mission that only produces *proposals* (ideas, routes, integrations, risks), never changes files (section 2.4) |
| Seeing and controlling it | none | per-project toggles, status, event log, tool-call ledger and stats in the Go gateway's bundled web app and in the decentralized web app (section 2.5) |

The concrete step that is new for the industry is the **acceptance contract**: an autonomous loop is not "done" because the model says
so. It is done when executable checks the *owner* wrote (commands in the sandbox, exit codes, file expectations) pass on the
current source, and the result is a **completion dossier**: source digest, check logs, outputs, tool ledger head hash, all
attached to the project. The model cannot edit the contract and cannot mark a mission complete.

## 2. How it works

```mermaid
flowchart LR
  U[Owner: toggle + goal + acceptance checks + caps] --> M[Mission engine on the gateway]
  M -->|every cycle| P[Plan: task-board tasks]
  P --> R[Agent run via orchestrator]
  R --> T[Tools: fs-workspace, context-pool, test-runner, lang-tools, git, repo-map, task-board]
  T --> L[(Tool ledger, hash chain)]
  R -->|writes| A{Owner approval}
  A -->|approve| R
  R --> C[Acceptance checks in sandbox]
  C -->|all pass| D[Completion dossier -> project]
  C -->|fail| P
  M -. caps / kill switch / key revoked .-> S[Stop, record reason]
  I[Auto Improve mission] -->|prompts: scope summary only| Q[Model on allowed nodes]
  Q --> Pr[(Proposals: ideas, routes, integrations)]
  Pr --> O[Owner triage: accept -> task-board, dismiss]
```

### 2.1 Tool-call orchestration (slice X1)

Lives in the gateway's agent-run loop; the model and the nodes stay untrusted.

- **Parallel read calls.** When the model proposes several `read` class calls in one turn they run concurrently (max 4),
  results are returned in proposal order. `write` and `exec` calls stay one at a time and still wait for approval.
- **De-duplication and a short result cache** per run: an identical read call (same tool, canonical arguments) within one
  run returns the earlier result marked `cached`. Cuts repeated `read_file` loops. The cache never crosses runs or keys.
- **Loop detection.** The same call three times, or no new information (all results cached) for four steps ends the
  run with failure code `tool_loop`; the model gets one warning step first.
- **Per-tool budgets** (`max_calls`, `max_result_bytes`) set by the run, capped by gateway settings.
- **Tool menus.** A run (or mission) states its goal; the gateway offers a small subset of the toolkit schemas (fewer tokens, fewer
  wrong calls). The set is a deterministic function of the goal's declared task type (`code`, `test`, `docs`, `research`), never a
  model decision.
- **Repair.** A call with invalid arguments returns a structured error with the schema path once (counted against the
  budget); no silent fixing, so a compromised model cannot widen a call.
- **Tool ledger.** Every proposed call and its outcome is appended to a per-run JSON-lines file with
  `entry_hash = SHA-256(prev_hash || canonical entry)`. The head hash is shown in the dashboard and stored in the dossier. It is
  tamper-evident for the operator, not a signature; signing the head with the gateway plan-signing key is a later option
  ([gateway-plan-signing.md](gateway-plan-signing.md)).
- **Stats (shared).** The per-tool counters are the toolkit thread's work; missions only add per-mission usage on top and read the same source. Counters per toolkit/tool: calls, errors, refusals, cache hits, approvals asked/granted/rejected, bytes, latency;
  per mission: steps, tokens, wall time, test pass rate. Exposed at `GET /v1/missions/stats` and Prometheus
  ([gateway-metrics.md](gateway-metrics.md)), label values only from the registry (no free text; CWE-117).

### 2.2 New and finished toolkits (owned by the "Prebundle dev MCP tools and context pooling" thread)

**Ownership (coordinator, 2026-11-10):** the toolkit work is that thread's. It is adding symbol lookup (`repo-map` below), a toolkit catalog tool and tool-call stats. This thread does **not** build toolkits; it needs from them: T4 `test-runner` (structured results) and sandbox-tool access with per-call approval, `repo-map`, and one shared tool-call stats source (section 2.1) that the missions dashboards read. The table is the wish list this design depends on, kept here so the dependencies are explicit.

All are registry manifests plus a runner plus tests, as ADR-019 requires. Order of value:

| Toolkit | Kind | Tools (class) | Notes |
|---|---|---|---|
| `test-runner` (T4) | sandbox | `run_tests` (exec) with a structured report; `rerun_failures` (exec) with tracebacks (both built; `rerun_failures` 2026-11-23 in `exec-sandbox` 0.4.0) | the "debugging" tool: parses pytest, `go test -json`, `node --test`, `cargo test` output into `{passed, failed, errors, failures[{name, message, trace}]}` |
| `lang-tools` (T4) | sandbox | `lint`, `format_check`, `type_check` (exec, fixed program list per language; built as `diagnostics` and, 2026-11-23, `format_check` in toolkit `quality`, read class) | read-only; no auto-fix without a `write_file` through approval |
| `git` (T4) | sandbox | `git_commit` (exec) in the project copy; no remote, no credentials | commits only paths the run wrote |
| `repo-map` | gateway | `symbols`, `references`, `dependency_graph` (read) | extends the context pool with a symbol index from the pool's chunks (regex per language, no code execution); lets a model navigate a big project cheaply |
| `task-board` | gateway | `task_list`, `task_get` (read); `task_update` (write class, project data, no node) | the plan of a mission lives here; humans edit it in both web apps; only the gateway-kind rule "no write tools" needs an ADR-019 change, see ADR-022 |
| `web-fetch` | gateway | `fetch_page` (read) | **allow-listed hosts only** (`GATEWAY_FETCH_ALLOW`, empty = off), HTTPS, no redirects off-list, SSRF block of private/link-local/metadata ranges after DNS resolution, size and time caps, result text-only and untrusted (CWE-918) |
| `mcp-bridge` (long route, X7) | gateway | tools of operator-listed external MCP servers, wrapped | the gateway acts as MCP *client* for servers the operator lists with a pinned tool-manifest digest; each external tool gets an access class chosen by the operator (default `exec`: approval required). Gives third-party integrations (issue trackers, CI, docs) without adding code per service |

Model access to `sandbox` tools (today refused): exec-class calls from a model always create an approval for the run's key,
the program and arguments are shown verbatim, the sandbox runner policy ([sandbox-runner.md](sandbox-runner.md)) still applies.
An owner may later grant a **scoped standing approval** (open question O1); the default is none.

### 2.3 Autopilot (slice X4)

A **mission** (`kind: autopilot`) belongs to one project and the key that started it (its *delegate*). Fields: `goal` text,
`acceptance` (list of checks, section 2.3.1), `caps` (section 2.6), `state`, usage counters, `dossier`.

One cycle:

1. **Orient.** Read the task board and the last cycle summary; ask the context pool for the relevant chunks. Prompt is built by the
   gateway from stored data; project text is placed in tool/user messages marked untrusted, never in the system message (as ADR-020).
2. **Plan.** The model returns at most 8 tasks (JSON, schema-checked); the gateway writes them to the task board with state `todo`.
   Malformed output = a failed cycle, not a guess.
3. **Work.** One agent run per task via the orchestrator with the task-type tool menu. Write calls create approvals for the delegate key
   (visible in both web apps, phone-sized). A mission with a pending approval is `waiting_approval` and uses no tokens while waiting.
4. **Verify.** The gateway (not the model) runs the acceptance checks in the sandbox on the project copy. Logs, exit codes and
   output files are stored as mission artifacts ([artifacts-and-exports.md](artifacts-and-exports.md)) with SHA-256.
5. **Decide.** All checks pass: build the **completion dossier** (source digest of the copy, check results, ledger head, usage) and set
   `completed`. Otherwise failing check output is fed back into step 1 of the next cycle. Cycle cap or no-progress rule
   (same failing check set for 3 cycles) = `stalled`, ask the owner.

#### 2.3.1 Acceptance checks

```json
{"acceptance": [
  {"id": "unit", "kind": "command", "program": "go", "args": ["test", "./..."], "expect_exit": 0, "timeout_s": 600},
  {"id": "readme", "kind": "file_exists", "path": "README.md"}
]}
```

Kinds: `command` (only programs from the sandbox runner's allow-list, no shell, arguments as an array; CWE-78), `file_exists`,
`file_contains` (fixed string). Only the owner or an editor can set or change them; changing them while running restarts the
cycle counter and is recorded. A mission with no acceptance checks cannot enter `completed`; it can only be `stopped` or `stalled`.

### 2.4 Auto Improve / Goal (slice X3)

A mission (`kind: improve`) with a **goal statement** ("grow adoption among self-hosters", "find integrations for CI systems").
It never gets file-write or exec tools. Each cycle (default every 6 h, minimum 15 min, capped per day):

- builds a **scope summary** from the project (instructions, memory notes, pool summaries, task board titles; not file contents, not secrets),
- asks a model for proposals in a fixed schema `{title, kind: feature|route|integration|risk|experiment, rationale, effort, steps[], sources[]}`
  (max 10 per cycle, text length caps),
- stores them in the project's **proposals** list, de-duplicated by normalised title,
- for `integration` proposals the model may use `web-fetch` (allow-listed hosts) to cite public documentation; citations are just URLs.

An owner **triages**: `accept` (creates a task-board task, optionally seeds an Autopilot goal), `dismiss`, or `snooze`. Nothing a proposal says is
executed. Which model resources it may use is the project's *resource scope*:

| Scope | Meaning | Default |
|---|---|---|
| `own` | nodes of trust `private`/`trusted` only (the operator's and known contributors') | **yes** |
| `public` | also `public` trust nodes and, via federation/discovery, the public network | no; separate toggle; prompts contain only the scope summary, never file contents ([public-network.md](../public-network.md)) |

### 2.5 Toggles, status and dashboards (slices X5, X6)

API (Go gateway; the decentralized TypeScript gateway implements the same shapes, section 10 for the order):

| Method | Path | Meaning |
|---|---|---|
| `GET` | `/v1/experimental` | which features this gateway has, whether the operator enabled them, global caps and usage today (any valid key; no secrets) |
| `PUT` | `/v1/projects/{id}/experimental` | project owner: `{autopilot: bool, auto_improve: bool, resource_scope: "own"\|"public", share_experience: bool}` (`share_experience`, default true, added 2026-11-12: see [network-self-training.md](network-self-training.md) section 4.3) |
| `POST`/`GET` | `/v1/missions`, `/v1/missions/{id}` | create (owner/editor of the project, feature on both globally and per project) / read |
| `POST` | `/v1/missions/{id}/pause\|resume\|stop` | delegate key or project owner; stop is final |
| `GET` | `/v1/missions/{id}/events` | SSE like agent runs (replayable by sequence) |
| `GET` | `/v1/missions/{id}/ledger` | tool ledger page with `entry_hash`/`prev_hash` |
| `GET` | `/v1/missions/{id}/dossier` | completion dossier + attached artifacts |
| `GET` | `/v1/missions/stats` | counters of section 2.1 for the caller's missions (admin: all) |
| `GET`/`POST` | `/v1/projects/{id}/proposals`, `.../{pid}/accept\|dismiss\|snooze` | Auto Improve results |
| `POST` | `/v1/admin/experimental/disable` | admin kill switch: stops every mission now and refuses new ones until re-enabled |

Both web apps get an **Experimental** section on the project page and an overview card:

- toggles (Autopilot, Auto Improve, resource scope) with a plain-language warning and the current caps,
- mission list with state, cycle, tokens/limits used, last event, and Pause/Stop,
- live **status log** (event stream), **tool-call table** (tool, class, outcome, cached, approval, duration), **stats** (calls per tool,
  tests passing over time, usage against caps), pending **approvals**, **proposals** with Accept/Dismiss, and the **dossier** download.

Frontends: the gateway-bundled app (`P2P-AI-Web/TypeScript`, Next.js, and the Go gateway's admin page for the operator switches/kill)
and the decentralized public app (`decentralized/web`, React). They call only the API above, same-origin, `Authorization` header,
and render all model text as text (no HTML), as the existing apps do.

### 2.6 Caps (fail closed)

Gateway settings (all optional; the **defaults are the limits**, and a missing or unparsable value uses the default):

| Variable | Default | Meaning |
|---|---|---|
| `GATEWAY_AUTOPILOT` | `false` | feature exists on this gateway; needs `GATEWAY_AGENT_RUNS` and `GATEWAY_WORKSPACE_TOOLS` |
| `GATEWAY_AUTO_IMPROVE` | `false` | feature exists on this gateway |
| `GATEWAY_MISSION_MAX_ACTIVE` | `2` | concurrent missions per gateway |
| `GATEWAY_MISSION_MAX_PER_KEY` | `1` | concurrent missions per key |
| `GATEWAY_MISSION_TOKENS_PER_DAY` | `200000` | tokens (prompt + completion) per key per UTC day across missions |
| `GATEWAY_MISSION_MAX_CYCLES` | `20` | cycles per mission |
| `GATEWAY_MISSION_MAX_HOURS` | `12` | wall clock per mission |
| `GATEWAY_MISSION_MIN_CYCLE_S` | `900` | minimum time between cycles (Auto Improve: also the idle floor) |
| `GATEWAY_FETCH_ALLOW` | empty | hosts `web-fetch` may reach; empty = tool absent |

A per-mission `caps` object can only lower these. Reaching any cap ends or pauses the mission with a recorded reason. Mission usage bills to the
delegate key's normal quotas and rate limits ([gateway-key-quotas]); a quota refusal pauses the mission.

## 3. How it is secure

Threat model (STRIDE) and controls:

| # | Threat | Control | Reference |
|---|---|---|---|
| T1 | A feature is on without anyone choosing it | three switches, all default off: gateway env, per-project toggle by the owner, a mission started explicitly; admin kill switch; unparsable setting = off | NIST CM-7, SA-8; CWE-1188; OWASP LLM06 (excessive agency) |
| T2 | Autonomous loop spends without bound | caps of 2.6 enforced by the engine before every model call; a counter that cannot be read is a refusal | NIST SC-5; CWE-770; OWASP API4 |
| T3 | Model writes or runs something nobody approved | writes and exec keep the per-call approval of the run's key; admins cannot approve; the engine has no approval power; no standing approval by default | NIST AC-3, AC-6; ADR-004; CWE-862 |
| T4 | Model declares itself done | completion only from acceptance checks the gateway runs; model cannot edit them | CWE-345; NIST SI-7 |
| T5 | Prompt injection through project files, web pages, tool output | all such text is an untrusted tool/user message, never system; model output only becomes (a) schema-checked JSON, (b) a proposal, (c) a tool call checked by policy | OWASP LLM01, LLM02; CWE-77 |
| T6 | Exfiltration through `web-fetch` or proposals | fetch is allow-listed, GET only, no query strings from the model beyond the listed host's path rules, no cookies, size cap; Auto Improve prompts hold the scope summary only; `public` resource scope is a separate opt-in and sends no file contents | CWE-918, CWE-200; NIST SC-7 |
| T7 | SSRF via redirects or DNS rebinding | resolve, check every address against the block list, connect to the checked address, re-check on each redirect (max 2, same allow-list) | CWE-918 |
| T8 | Mission outlives the right to act | every cycle and every step re-checks: key valid and not revoked, project membership and role, feature switches, caps. Failure stops the mission | NIST AC-2, AU-2; CWE-613 |
| T9 | Cross-project or cross-key leakage | mission, ledger, proposals and dossier are keyed by project and delegate; reads follow project roles; deleted with the project or key purge | CWE-639; OWASP API1 |
| T10 | Tampered or lost evidence | hash-chained ledger, dossier stores source digest, check log hashes; files are written owner-only | NIST AU-9, AU-10; CWE-345 |
| T11 | Log injection / secrets in logs | event text escapes control characters, length-capped; check output is truncated (64 KiB per check) and stored as an artifact, never in metrics labels; known secret patterns are redacted before storage (best effort, documented as such) | CWE-117, CWE-532 |
| T12 | Dishonest or compromised public node sees prompts | `own` scope by default; trust levels apply to every mission call; public nodes get no file contents and no tools | trust levels, ADR-013 |
| T13 | Dashboard XSS | model text rendered as text; CSP unchanged; no HTML from the API | ASVS V5, V14.4; CWE-79 |
| T14 | Runaway restarts after a crash | mission state is stored; after restart a `running` mission becomes `paused` with reason `gateway_restart` until a person resumes | fail closed |

Not claimed: this design does not make a deployment compliant with any framework; that needs an assessment.

## 3a. What slice X3 ships (built)

- Settings `GATEWAY_AUTO_IMPROVE` (default `false`) and `GATEWAY_MISSION_MAX_ACTIVE` (2), `_MAX_PER_KEY` (1), `_MAX_CYCLES` (20), `_MAX_HOURS` (12), `_MIN_CYCLE_S` (900), `_TOKENS_PER_DAY` (200000). Out-of-range values are start-up errors. All are in the admin wizard schema.
- Routes: `GET /v1/experimental`; `GET`/`PUT /v1/projects/{id}/experimental` (owner flips `auto_improve` and `resource_scope` `own`|`public`; `autopilot: true` is refused); `POST`/`GET /v1/missions`, `GET /v1/missions/{id}`, `.../events?after=N`, `POST .../pause|resume|stop`, `GET /v1/missions/stats`; `GET /v1/projects/{id}/proposals`, `POST .../proposals/{id}/accept|dismiss|snooze`; `POST /v1/admin/experimental/disable|enable` (kill switch). Events are polled with `after` (no SSE yet).
- Storage: `GATEWAY_WORKSPACE_DIR/missions/missions.json`, owner-only, atomic. A damaged file stops start-up. Running missions come back `paused` (`gateway_restart`); the kill switch survives a restart. Deleting a project deletes its flags, missions and proposals.
- Every cycle re-checks the kill switch, feature, project toggle, key, model allow-list, project role (editor or owner), scope and caps before the model is called. Reasons recorded: `admin_kill`, `feature_off`, `project_toggle_off`, `key_revoked`, `model_not_allowed`, `access_lost`, `role_lost`, `scope_changed`, `max_hours`, `max_minutes` (the optional finer limit, see below), `max_cycles` (completed), `daily_tokens`, `quota_exceeded`, `model_errors` (3 failed cycles).
- Cycle: scope summary (project name, description, up to 60 file paths; no file contents, no summaries yet) plus the goal go to a model on nodes of at least `trusted` (scope `own`) or the key's level (`public`); the answer is parsed as strict JSON (max 10 proposals, cleaned and capped text, https links shown as text only, duplicates by title skipped, 200 per project).
- Backlog quality (`missions_improve_quality.go`): (1) with `GATEWAY_AUTO_IMPROVE_FORMAT` (default true) the call carries the JSON Schema of the answer, so Go and Python nodes make Ollama produce valid proposal JSON with `kind` and `effort` limited to the allowed words; a failed constrained call is repeated once without the schema (event `proposal_format_fallback`). (2) Near-duplicates: a title that shares at least two words and 75% of its meaningful words with a known title (stop words dropped, light stemming, so "Add rate limiting to the API" equals "Rate limit the API") is counted in the `cycle_done` event ("N already known") and not stored. (3) "Do not propose again": the titles the owner dismissed are listed first in the prompt (newest 20) as rejected, and a dismissed proposal blocks its near-duplicates for good, because proposals are decided, never deleted. Security: the schema is fixed gateway data (CWE-400, CWE-770), the comparison is linear and uses no regular expression on model text (CWE-1333), and the answer is still parsed strictly (CWE-20). Not yet run on a real model.
- Tests: `missions_test.go` (access, toggles, caps, kill switch, revoked key, lost role, restart, parser). Cloud `go vet` and `go test ./... -race` pass.
- Web app (slice X5, `P2P-AI-Web/TypeScript`): page **Experimental** (`/app/experimental`) with the project picker, Auto Improve toggle and resource scope (owner only), start form, mission cards (state, cycle, tokens, Pause/Resume/Stop), a polled status log, stats cards, and proposals with Accept/Snooze/Dismiss. It talks to the gateway only through `/api/experimental/*`, an allow-listed proxy (`src/lib/experimental.ts`) that signs with the signed-in user's own gateway key and refuses to run without `GATEWAY_PER_USER_KEYS`. The admin kill switch is not reachable from the web app (use the gateway admin key). Tests: `tests/unit/experimental.test.ts`.
- Decentralized public app (slice X6): `decentralized/gateway` has the same API (`missions.ts`, `mission_routes.ts`, `DGW_AUTO_IMPROVE`, `DGW_MISSION_*`; see [decentralized-gateway.md](decentralized-gateway.md)) and `decentralized/web` has an **Experimental** tab with the same controls as the Next.js page. Autopilot is not offered there.
- Metrics: `/metrics` exposes mission and proposal gauges and counters (see gateway-metrics.md). Not yet: the pool summary in the Auto Improve prompt.

## 3b. What slice X4 ships (built): Autopilot in the Go gateway

- Setting `GATEWAY_AUTOPILOT` (default `false`). Start-up fails unless `GATEWAY_AGENT_RUNS`, `GATEWAY_WORKSPACE_TOOLS` and `GATEWAY_EXEC` (`admin` or `all`) are on. It is in the admin wizard schema. The mission caps are the same `GATEWAY_MISSION_*` settings; an Autopilot mission defaults to 20 cycles.
- The owner switches it on per project with `PUT /v1/projects/{id}/experimental {"autopilot": true}`. The change is merged into the stored flags, so switching one feature never switches the other. Switching it off stops every Autopilot mission of the project at once.
- `POST /v1/missions` with `"kind": "autopilot"` and `"acceptance"`: 1 to 8 checks, each `{"id", "kind": "tests", "framework"}` (cargo, go, make, npm, pytest, unittest) or `{"id", "kind": "command", "argv": [...]}` (an argv array, no shell, same validation as `run_command`), with optional `cwd` (inside the workspace), `expect_exit` (0 to 255) and `timeout_s` (1 to 300). Needs the editor role, `GATEWAY_EXEC` for the key and the project's node copy.
- One cycle: follow the agent run of the last step (a change that waits for approval shows as `waiting_approval`, and nothing else happens meanwhile); run all checks on the copy through the ordinary tool path (`run_tests` / `run_command`, so role, exec policy, trust level, node slots and tool stats all apply); if every check passed, finish with the dossier; otherwise ask a model for a plan of up to 8 small tasks (once, when no task is left), and start ONE agent run for the next task with the read tools plus `write_file` and `make_directory`. Every write waits for the delegate key's approval, which only a person gives.
- Completion is decided only by the checks. The model is never asked whether the project is done. The dossier (`GET /v1/missions/{id}/dossier`) holds the check results with the tail of stdout and stderr (16 KiB each, control characters removed, SHA-256 of the evidence), the source manifest digest the runner reported, the project version, the agent runs, tool calls, tokens, cycles and the task board. The evidence is the runner's own report; export the project to keep the source with it.
- Broken tests rank worst (2026-11-12): a tests check whose module could not be imported or collected (unittest `_FailedTest` / "Failed to import test module", pytest "ERROR collecting" / "errors during collection", or a top-level `SyntaxError`, `IndentationError`, `TabError` line) now scores as the worst result of that check. Before, it counted as one failing test and could rank better than the honest failures it replaced, so rollback kept the broken file (eval round 5: `inventory` ended with `report.py` written on one line, `config_merge` with `config.py` holding `<updated_content>`). Now such an attempt is undone like any other worse attempt. The output is untrusted, so this can only rank a result worse, never pass it. Mission reads also show `tasks_retried`: done tasks that best-of-N put back on the board after a rollback undid their change (the smoke check "finished tasks are never lost" counts them).
- Find-definition hint (2026-11-12): when a work run is offered `find_definition` (toolkit code-nav, [code-nav.md](code-nav.md)), its task gets a fixed gateway sentence, before the copied DATA, telling it to look up where the failing function or class is defined and fix it there. It is gateway text only, never text from files or the model.
- Final check after the time limit (2026-11-15): when `max_minutes` or `max_hours` runs out while an agent run is open, the gateway cancels that run, verifies the copy once (the run's writes are already in it) and then stops: passing checks complete the mission with its dossier, failing ones stop it with the limit as reason. No new work starts, and a grace period of 25 minutes bounds the overshoot. Event `final_check`. Eval round 8 lost a fixed task (`two_bugs`) because the stop came before the checks.
- Minute limit (2026-11-12): a create request may set `max_minutes` (whole number, 1 to `max_hours`×60; left out means the hour limit alone). The gateway checks it before every step with the hour limit, the smaller wins, and the mission stops with the reason `max_minutes`. It can only shorten a mission, never lengthen it past the gateway's `GATEWAY_MISSION_MAX_HOURS` cap. A step that is already running (one agent run or check) finishes first, so a mission can end up to one step after the limit. `deploy/smoke_autopilot.py` sets it five minutes below `SMOKE_AP_TIMEOUT_S`, so a long eval task ends with a recorded reason instead of the harness giving up on a running mission.
- Stop reasons added: `checks_unavailable_<code>` (pause: a check could not run, for example `no_copy`; fix the copy or policy and resume), `stalled` (pause: the same checks failed on 3 verifications in a row), `run_errors`, `exec_not_allowed` (stop: the operator narrowed `GATEWAY_EXEC` or switched tools off), `max_cycles` (stop). Stopping, pausing, the kill switch and a lost key also cancel the agent run of the mission.
- Mission view adds `run_id`, `waiting_approval`, `tool_calls`, `verifications`, `checks_passed`/`checks_total`, `tasks_done`/`tasks_total`, `has_dossier`; `GET /v1/missions/{id}` adds `acceptance`, `tasks`, `checks`, `runs`.
- Tests: `missions_autopilot_test.go` (config policy, off by default, acceptance parser with hostile input, text helpers, completion with dossier, stall, unrunnable checks, waiting for approval, re-authorisation, exec policy) against a fake sandbox node, with the agent run replaced by a stub. Cloud `go vet` and `go test ./... -race` pass. A run on a real node, real model and real approvals is part of the next batched PC pass.
- Test scoring: a "tests" check also keeps the parsed result of `run_tests` (`structured.tests`: passed, failed, skipped, total, up to 20 failing test names; self-reported by the runner, cleaned and clamped). The failing names go to the planning prompt, and the stall signature includes the failure count and names, so fixing some tests is progress and does not count toward `stalled`. The mission view adds `tests_failed`.
- Retries learn from earlier attempts (added after the first real-model run, where a 14b model stalled after two blind attempts): the mission keeps what each agent run reported (cleaned, 500 characters, last 6), shows it to the planner and the next run as "earlier attempts, do not repeat", and plans again after any run that left the failures unchanged (the rest of the old plan is marked `skipped`). `stalled` now needs 4 verifications with the same failures, that is 3 attempts that changed nothing (the base budget, see the next item).
- Fail-safe retry and size-based budget: instead of pausing at the first stall, a mission doubles its allowance and tries again. A level is one escalation; each doubles the tolerated attempts, the cycle cap (bounded by 8x the owner's cap and 1000), the model calls per run (16 at level 0, capped by the run limit of 32), the soft tool-call budget per run (24 at level 0) and the run time (15 min at level 0, capped at 1 hour). How many base attempts and doublings a mission gets depends on the model size: up to 3B parameters 9 attempts and 3 doublings (9, 18, 36, 72), up to 7B 6 attempts and 3 doublings, larger or unknown models 3 attempts and 1 doubling (3, 6). The size comes from `GATEWAY_AUTOPILOT_MODEL_SIZES` (`name=billions,...`) or the number before `b` in the model name; an unknown size counts as large. Each escalation is an `escalated` event and the mission view shows `escalations` and `cycle_limit`; the dossier records `escalations`. Unchanged hard limits: the daily token cap, max hours, the kill switch, re-authorisation every cycle and approvals. Runs now also offer `run_tests`, `run_command`, `git_status`, `git_diff` and `git_log`; the exec tools wait for the delegate key's approval like writes, and when an extra tool is not offered the run falls back to the base set.
- Progress ledger, change of direction and chunking (added after a 7b run bounced between 7/64 and 8/64 tasks): finished tasks are never dropped from the board (overflow is counted in `tasks_archived`), a run that changed no file marks its task `noop` instead of `done`, and the planner and run prompts list the finished tasks as "do not redo". When the same failures come back twice, the mission changes direction by cycling a strategy (small tasks of one file and one failing test, a different approach, diagnose first) and focuses runs on one failing test. Prompts for models under 8B are smaller (failing output 1500 bytes, 3 attempts, 8 KB per run prompt, 30 files).
- Assist model (EXPERIMENTAL, off by default): an owner may name an `assist_model` when starting an Autopilot mission, for example an Ollama cloud model (`gpt-oss:120b-cloud`) served by a node's Ollama. The assist model writes every plan, and after the first fail-safe retry it also does the agent runs (`assist_handoff` event), so a small local model that is stuck hands the edits to a stronger one. The model must be on the operator's `GATEWAY_AUTOPILOT_ASSIST_MODELS` allow-list and usable by the key; the mission gate re-checks both every cycle, so removing a model from the list stops the mission (`assist_model_not_allowed`). Privacy: a cloud model receives the goal, file names, failing check output, earlier attempts and the content of the files its runs read; leave the list empty unless that is acceptable. The view shows `assist_model` and `assist_calls`.
- Run tools: besides the file tools, an Autopilot run is offered `find_definition` (which file defines a name, [code-nav.md](code-nav.md)), `workspace_diff` (what the run changed since a snapshot, [workspace-snapshots.md](workspace-snapshots.md)), `replace_in_file`, `run_tests`, `run_command`, read-only git, `diagnostics` (linters and type checkers) and `run_python` (a throw-away Python run in the sandbox, nothing kept) when the gateway has them. Exec tools wait for approval like writes.
- Rollback to the best state: with `GATEWAY_AUTOPILOT_ROLLBACK` (default true) the mission saves a snapshot of the node's project copy each time its checks reach a new best failure score (event `snapshot_saved`), and when a later attempt makes the score worse it restores that snapshot before planning again (event `rolled_back`; the attempt is marked as undone, and planning works from the best state's results). It uses the workspace snapshot tools of fs-workspace 1.3.0 ([workspace-snapshots.md](workspace-snapshots.md)). One snapshot per mission: the old one is dropped before a new one is saved, and it is dropped when the mission stops, pauses or completes. A node without the tools gives `rollback_unavailable` once and the mission goes on without rollback; a failed restore (`rollback_failed`, for example after a commit, when the node drops all snapshots) forgets the snapshot. Security: a restore brings back only writes that were approved before, so it needs no new approval; it runs only between agent runs, so no approval of the same copy can be waiting (NIST AC-3, CM-3); every save and restore is in the hash-chained event log with the snapshot id and manifest digest (AU-2, AU-9). Not yet run on a real model.
- Best-of-N for small models: with `GATEWAY_AUTOPILOT_BEST_OF_N` (default 3, 1 to 4, 1 = off) and rollback on, a task whose agent run did not reach a new best score is tried again from the best state, up to N runs in all (event `candidate`); a candidate that only equals the best is undone too, so candidates are independent. Later candidates run at temperature 0.3, 0.6 and 0.9 (the first keeps the small-model default of 0). The checks are the verifier: rollback keeps the best candidate, and the planner moves on after an improvement or after N tries. Only for models under 8B parameters. Each candidate is an ordinary agent run with the same approvals and caps; the stall and cycle limits count every candidate. Cost: up to N times the agent-run compute per task. Not yet run on a real model.
- Repository map: with `GATEWAY_AUTOPILOT_REPO_MAP` (default true) the plan prompt lists, for up to 8 files named in the failing output or the goal, what each file defines: kind, name and line (`missions_repo_map.go`, definitions from the context pool's line patterns; no index build is needed). The plan can then point at a function instead of a file, which saves a small model the search steps. The map is built from the project's saved version, so edits still waiting on the node copy are not in it. Bounds: 12 names of 60 characters per file, 1200 bytes for models under 8B and 3000 bytes otherwise; a line that does not fit is left out. Security: names are project text, cleaned of control characters and placed under the DATA header (CWE-150, OWASP LLM01); files are read with a size cap and a digest check (CWE-400, CWE-345). With a cloud assist model the definition names are sent to the cloud together with the file names. Not yet run on a real model.
- Short output: with `GATEWAY_AUTOPILOT_TERSE` (default false) the work prompt asks the model not to explain its steps or repeat code in its replies, only to call the tools and end with one short line (`workSystemFor` in `missions_autopilot.go`). Why: on the PC's CPU the 7B model writes about 5 tokens a second, and writing was about 85% of model time in eval round 8. Off keeps the prompt byte for byte, so earlier rounds stay comparable. Security: the short prompt keeps the DATA rule and the tool-only rule (OWASP LLM01); approvals and caps are unchanged.
  - Measured in quick round 2 against quick round 1 (same model on CPU; [round 1](../../HistoryTest/runs/2026-11-15_035700Z_autopilot_d543eb2/RUN.md), [round 2](../../HistoryTest/runs/2026-11-15_045200Z_autopilot_bcb91d2/RUN.md)). Generated tokens fell 43% (2,699 to 1,532), time in model calls fell 23%, and task time fell 44% (1,421 s to 795 s). The passes fell from 2 of 3 to 1 of 3: inventory failed.
  - Round 2 also used a short plan prompt (1 to 3 tasks, titles under 8 words). Its plans named no file or function; on inventory it was "Identify issues" three times, against "Open report.py" in round 1. Plans are a small share of the tokens, so since 2026-11-15 the switch shortens only the work prompt and the plan prompt stays the default.
- Automatic test runs: with `GATEWAY_AUTOPILOT_AUTO_TEST` (default false), after a work-run step that changed a file, the executor runs `run_tests` with the mission's first tests check and adds the result to that step's tool result (`agentInput.autoTest`, `autoTestArgs`; event `tool.auto_test`). Why: in eval round 8, 30% of all generated tokens were "done" replies that the finish guard sent back (61 times "run the tests first", 48 times "you changed nothing"), plus the model's own `run_tests` calls. With the result already in view, the model can fix or finish in one step. Security: the call is an ordinary `run_tests` call with owner-written, validated arguments. It goes through the same policy, approval and tool budget as a model call (NIST AC-3, CWE-770).
- Protected tests: with `GATEWAY_AUTOPILOT_PROTECT_TESTS` (default false), a work run may not write test files (`testFileName` and `writesTestFile` in `agent_runs_exec.go`). The write is refused at once with `test_file_protected`, before any approval, and does not count as a change. Why: in the final speed-up batch, one inventory sample spent its whole third cycle editing `test_shop.py`, although the goal says not to; the edits were rolled back, and the cycle was lost. Leave it off for goals that write or fix tests. Security: the checks stay the judge of the outcome (CWE-345).
- Pace of Auto-approve missions: a mission with Auto-approve looks at its running agent run every 2 s and waits 2 s after a plan, instead of 10 s and 20 s (`autopilotPace` in `missions_autopilot.go`; the mission clock now ticks every second). With no person in the loop, each pending call used to wait for the next 10-second look. In quick round 1 the waits were about 270 of 1,421 task seconds. Missions without Auto-approve keep the old pace. Security: the looks read in-memory state only; caps, the approval guard and the audit events are unchanged.
- Measured and not changed (rounds 5 to 8 logs, 2026-11-15, [2026-11-15_042043Z_autopilot_4ec9b54](../../HistoryTest/runs/2026-11-15_042043Z_autopilot_4ec9b54/RUN.md), `scripts/autopilot_log_replay.py`):
  - Answer cap on tool steps: no single model answer in round 8 was longer than 906 tokens (median 130, p99 821). A cap of 1024 or more would save nothing, and a lower cap would cut whole-file writes in the middle.
  - Tighter stall rule for evals: a replay of the stall rule on the round 5 to 8 logs shows that "end after 2 verifications with no fewer failures" would have ended 12 of the 19 passing tasks before they passed, including round 8's lru_cache, intervals, off_by_one and slugify. Ending after 4 would still have lost 4 passes (two_files three times, inventory once). On the quick tier the cycle cap of 3 already ends hopeless tasks after 3 or 4 checks.
- Import reach: under the same switch the plan prompt also lists, for the test files among those named in the failing output or the goal, a chain of project files they import ("test_app.py -> app.py -> util.py", `missions_reach.go`). It exists because of eval task `two_files`: the failing test only imports `app.py`, the bug is in `util.py`, and a 7B model kept rewriting `app.py` (eval round 4). Python (`import a.b`, `from a import x`) and relative JavaScript/TypeScript imports are resolved against the project's own file list; package names are ignored. Bounds: at most 3 files per chain, 8 chains, half of the map's byte budget; a direct import alone is not listed (the file list already says it). Security: module names are checked against a character allow-list and only ever used as keys into the project's file list, never as real paths (CWE-22); files are read with a size cap and a digest check; output is cleaned and stays under the DATA header (CWE-150, OWASP LLM01). Limits: first import of each file only, no dynamic imports, no other languages. Not yet run on a real model; the next PC eval round shows whether it moves `two_files`.
- Constrained plans: with `GATEWAY_AUTOPILOT_PLAN_FORMAT` (default true) the planning call carries the JSON Schema of a plan (`{"tasks":[{"title","detail"}]}`, `missions_plan_format.go`). A node that knows the optional `format` field of `run_inference` (Go and Python nodes) hands it to Ollama, which can then only produce text of that shape, so a small model no longer loses a cycle to `bad_json` or `no_json`. Other nodes ignore the field. If the constrained call fails, the plan is asked for once more without the schema and the mission records `plan_format_fallback` with the error code; `no_capacity`, `no_eligible_node`, `model_not_found` and a closed request are not retried. Security: the schema is a constant of the gateway, never built from project or request text (CWE-400, CWE-770), and the answer is still parsed strictly and bounded by `parseTasks` (CWE-20). Not yet run on a real model.
- Assist cap: each plan and each agent run done by the assist model counts in `assist_calls`. At `GATEWAY_AUTOPILOT_ASSIST_MAX_CALLS` (default 40) the mission goes on with its own model and records an `assist_capped` event, so a long mission cannot run up an unbounded cloud bill or keep sending the project to the cloud.
- Auto-approve (EXPERIMENTAL, off by default): the operator allows it with `GATEWAY_AUTOPILOT_AUTO_APPROVE=true`, and the owner turns it on per mission (`auto_approve: true`, the "Auto-approve" box on the start form). The gateway then approves every write and exec call of the mission's agent runs without a person, logs each one (`auto_approved` event with tool and path, a gateway log line, counter `auto_approved`) and allows the runs twice the steps and tool calls (still within the run limits). Re-checked every cycle: switching it off on the gateway stops the mission (`auto_approve_not_allowed`). Caps, the kill switch and re-authorisation are unchanged. Risk: no human review of changes (OWASP LLM06); use it for throw-away or trusted projects, such as the Autopilot e2e stack, which has no web UI.
- Auto-approve guard (on by default): even with Auto-approve, the gateway does not approve a call that touches a protected path (CI and automation files such as `.github/`, version control internals, key and credential files, `.env`) or that writes content shaped like a credential (private key block, cloud or Git host token, JWT). For `apply_patch` the guard reads the paths inside the patch, and a patch it cannot read is held too. The call is not rejected: it waits for a person like any change without Auto-approve, the mission records `auto_approve_held` once with a fixed reason (never the content) and counts it in `auto_held`, and the web panel shows the count. `GATEWAY_AUTOPILOT_AUTO_APPROVE_GUARD=false` turns the guard off for throw-away stacks. Full list: [files/autopilot-approve-guard.md](../files/autopilot-approve-guard.md).
- Auto-approve and the web (not switchable): Auto-approve never approves a request of `web_fetch` to a website that is not in `GATEWAY_NET_ALLOWED_HOSTS`, and once a run has read a web page (`web_content: true` on the run) it approves nothing more for that run, no write and no command, because a page can carry instructions for the model or ask it to send project data out in an address. Those calls wait for a person and are recorded as held like the guard's ([web-fetch.md](web-fetch.md), "In Autopilot").
- Tamper-evident event log: every mission event (Autopilot and Auto Improve) carries `hash`, the SHA-256 over the previous event's hash and its own fields. `GET /v1/missions/{id}/events` answers with `head_sha256` and `chain_ok` (the kept events verify), the completion dossier records `events_head_sha256`, and the gateway log line at every mission end carries `events_head`. An event edited in or removed from the stored mission breaks the chain. It is integrity evidence, not a signature: someone who can rewrite the whole stored mission can recompute it, which is why the head is also written to the log and the dossier. Keep the gateway log somewhere the gateway cannot rewrite if you rely on it.
- Environment awareness: a mission's acceptance checks run in one place, the sandbox runner next to the node that holds the project copy. Each cycle the gateway reads that environment from the node's capability record (OS family, distribution, version, architecture, image) and the distinct other environments attached nodes offer at the mission's trust level. The agent run is told where its change is tested, what is not tested, to prefer portable code and not to claim more; the mission view shows `environment` and `other_environments`; the dossier records `verified_on` and `not_verified_on`, and its note says a pass covers that one environment only. The text is node-reported: cleaned, bounded (160 bytes each, 6 others) and placed in the data part of the prompt. Testing one mission on several operating systems is not built yet (planned as an environment per acceptance check).
- Small-model editing: Autopilot runs also get `replace_in_file` (toolkit `edit`), an exact search-and-replace that small models handle much better than rewriting a whole file with `write_file`. The run prompt tells the model to prefer it for small edits. Errors are hints the model can act on (`old_text_not_found` with the line count, `old_text_ambiguous` with the count). Progress detection counts every successful write tool (`writes` on the run).
- Measured outcome on every attempt (grounded reflection, after Reflexion): the attempt list the planner and the next run see now ends each entry with what the checks measured after it, for example `-> RESULT: 1 check(s) and 2 test(s) failing; WORSE than before: this change broke something; undo it or fix what it broke`. A model's own "I fixed it" no longer stands alone. Fixed wording and numbers only, no check output.
- Context condenser inside a run (after OpenHands): an Autopilot run whose messages grow past 4 times its prompt budget (32 KB for models under 8B, 96 KB otherwise) folds its oldest tool results to their first 300 bytes and keeps the newest 3 whole (event `context.condensed`). Before, a long run of a small model ended with `context_limit`. No extra model call.
- Syntax-checked edits (after SWE-agent): `replace_in_file` parses Go and JSON files before writing (in the gateway, parse only, nothing runs). An edit that breaks a file that parsed before is refused with `edit_breaks_syntax` and the parser message, so the model fixes it in the same run. A successful edit answers with `context`, the numbered lines around the change (at most 2 KB), so the model sees the result without reading the file again. Other file types are not checked yet.
- Test-in-the-loop (finish guard): an Autopilot agent run that tries to finish without having changed a file, or after a change without calling `run_tests`, gets a fixed reminder instead of ending (at most 2 per run, event `run.nudged`). A small model then tries its fix and sees the test result inside the same run, instead of waiting a whole cycle. Ordinary agent runs are not affected.
- Progress means fewer failures: a check result only counts as progress when it is strictly better than the best seen so far (fewer failing checks, then fewer failing tests; `best_fail` in the stored mission). Failures that only change, or get worse, count toward the stall limit and the change of direction (`no_progress` event). Before, any different failure reset the counter, so a mission bouncing between two states never escalated.
- Files named first: project files that the failing output or the goal names (full path, or a base name with an extension, up to 8) are listed first in the planning prompt, so the small-model limit of 30 files never cuts them off, and the run prompt says to read them first.
- Fewer wasted checks: when the last agent run wrote no file, the source on the node copy is unchanged, so the previous failing result is reused (`checks_reused` event) instead of running the checks again. Only a failing, error-free result of the same project version is reused; a pass is never assumed.
- Fixed: "did the run change a file" now comes from the files the run wrote (its artifacts). Agent writes land in the node's workspace copy, not in the gateway's project store, so the earlier project-version comparison counted every run as `no_edit`/`noop`.
- Closing the loop: the titles (not the text) of proposals the owner accepted in Auto Improve, up to 10, go to Autopilot's planning prompt as data, so what a person approved of steers the work. Dismissed and new ideas are not sent.
- Web app (`P2P-AI-Web/TypeScript`, `src/components/autopilot-panel.tsx`): the Experimental page has the Autopilot toggle (owner), a start form with the acceptance-check editor (tests by framework, or a command as space-separated words run without a shell), and for each Autopilot mission: check/task/tool-call/verification counters, the task board, per-check results with the runner's output as text, the waiting change with its exact arguments and Approve/Reject (bound to the arguments' SHA-256), and the completion dossier. The proxy gained two allow-listed routes: `GET missions/{id}/dossier` and `GET|POST runs/{id}/approvals`. Gateway-wide tool-call tables stay admin-only (`/v1/toolkits/stats`); the page shows the mission's own tool-call count.
- The decentralized gateway and its web app do not offer Autopilot (they hold no project files on nodes); the Experimental tab says so.

## 4. How to use it (target experience; Auto Improve part available since X3)

```sh
# operator: turn the features on (they are off by default)
GATEWAY_AGENT_RUNS=true GATEWAY_WORKSPACE_SYNC=true GATEWAY_WORKSPACE_TOOLS=true GATEWAY_AUTOPILOT=true GATEWAY_AUTO_IMPROVE=true ./gateway
# owner: switch on for one project, in the web app's Experimental section, or:
curl -X PUT -H "Authorization: Bearer $KEY" -d '{"autopilot":true,"auto_improve":true,"resource_scope":"own"}' $GW/v1/projects/$PID/experimental
# start an Autopilot mission with an acceptance contract
curl -X POST -H "Authorization: Bearer $KEY" -d @mission.json $GW/v1/missions
```

## 5. Dependencies

No new third-party dependency is planned for slices X1 to X6 (Go standard library; React/Next already in use). `mcp-bridge`
(X7) would use the MCP wire format only; whether to add an SDK is decided in that slice with a live CVE check (CLAUDE.md section 2).

## 6. Limitations and known risks

- Latency: each tool call is a node heartbeat round trip; a cycle takes minutes. Autopilot is a background worker, not an interactive tool.
- Small local models plan poorly. The orchestrator limits damage (menus, caps, checks) but cannot make a weak model good; quality improves with
  a better model assigned to the project.
- Redaction of secrets in stored logs is pattern based and will miss some; keep secrets out of project files and acceptance commands.
- The ledger is tamper-evident to someone who holds the head hash, not tamper-proof against a gateway operator who rewrites everything.
- `public` resource scope reveals the project's scope summary to nodes the operator does not know; keep it off for private projects.
- Auto Improve proposals can be wrong or unoriginal; they are a prompt for a person, never a plan to execute unattended.

## 7. Troubleshooting (target)

- Toggle is greyed out: `GET /v1/experimental` shows which gateway switch is off or which dependency (agent runs, workspace tools) is missing.
- Mission `paused: gateway_restart`: resume it; nothing was lost, the cycle restarts.
- Mission `stalled`: the same checks failed three cycles; read the dossier-in-progress logs, adjust the goal or checks, resume.
- `quota_exceeded`: the delegate key's daily mission token budget is used; it resumes at 00:00 UTC if the mission is not past a cap.

## 8. Tests and verification plan

Unit: orchestrator (parallel order, cache, loop detection, budgets, ledger chain verification, tamper detection), mission state machine
(every transition incl. restart, revoke, cap hit), cap arithmetic (overflow, negative, unparsable settings), acceptance check parser
(argument arrays only, program allow-list), web-fetch SSRF table (IPv4/IPv6 private, mapped, metadata, rebinding, redirects),
proposal schema (oversize, wrong types, duplicates). Fuzz the plan/proposal JSON parsers (as [fuzz-testing.md](fuzz-testing.md)). Frontends: Vitest for the components,
the phone-width browser check for the decentralized app, Playwright for the Next.js app. Cloud `go vet`, `go test -race`, `tsc`, `npm test`
only; one Docker pass after the batch. Security scans: Semgrep/CodeQL on the slice, `govulncheck`/`npm audit` in the batch.

### Test evidence (eval rounds on the PC, 7B model on CPU)

| Round | Commit | Result | HistoryTest run |
|---|---|---|---|
| 1 | c27a02c | 5 of 5 easy tasks | [2026-11-11_060704Z_autopilot_c27a02c](../../HistoryTest/runs/2026-11-11_060704Z_autopilot_c27a02c/RUN.md) |
| 2 | be60b4a | 3 of 5 easy tasks (broken writes) | [2026-11-11_085500Z_autopilot_be60b4a](../../HistoryTest/runs/2026-11-11_085500Z_autopilot_be60b4a/RUN.md) |
| 3 | c59c66a | 2 of 5 hard tasks | [2026-11-11_110300Z_autopilot_c59c66a](../../HistoryTest/runs/2026-11-11_110300Z_autopilot_c59c66a/RUN.md) |
| 4 | 8c8bc8b | 5 of 10 (write guard) | [2026-11-11_145500Z_autopilot_8c8bc8b](../../HistoryTest/runs/2026-11-11_145500Z_autopilot_8c8bc8b/RUN.md) |
| 5 | c726091 | 6 of 10 (import reach; two_files passes) | [2026-11-11_192300Z_autopilot_c726091](../../HistoryTest/runs/2026-11-11_192300Z_autopilot_c726091/RUN.md) |
| 6 | 19f7c12 | 6 of 10 (find_definition, broken files rolled back; inventory passes, two_files fails) | [2026-11-12_005200Z_autopilot_19f7c12](../../HistoryTest/runs/2026-11-12_005200Z_autopilot_19f7c12/RUN.md) |
| 7 | 13f8b01 | weak tasks repeated: 3 of 11 runs (A arm, hints off) | [2026-11-14_184812Z_autopilot_13f8b01](../../HistoryTest/runs/2026-11-14_184812Z_autopilot_13f8b01/RUN.md) |
| 8 | e0bb96f | hints on (B arm): seed 4 of 5, weak 1 of 10 | [2026-11-14_193900Z_autopilot_e0bb96f](../../HistoryTest/runs/2026-11-14_193900Z_autopilot_e0bb96f/RUN.md) |
| quick 1 | d543eb2 | quick tier baseline: 2 of 3 (calc, inventory; two_files stopped at 3 cycles), 41 min wall, 52% of task time in the model | [2026-11-15_035700Z_autopilot_d543eb2](../../HistoryTest/runs/2026-11-15_035700Z_autopilot_d543eb2/RUN.md) |
| quick 2 | bcb91d2 | short-output prompts on: 1 of 3 (calc; inventory and two_files stopped at 3 cycles), 43% fewer generated tokens, 44% less task time, short plans named no file | [2026-11-15_045200Z_autopilot_bcb91d2](../../HistoryTest/runs/2026-11-15_045200Z_autopilot_bcb91d2/RUN.md) |

Cloud unit runs of the 2026-11-12 changes: [minute limit](../../HistoryTest/runs/2026-11-12_002038Z_autopilot_a583c3e/RUN.md), [find_definition hint](../../HistoryTest/runs/2026-11-12_002846Z_autopilot_a49744b/RUN.md), [broken tests rank worst](../../HistoryTest/runs/2026-11-12_004627Z_autopilot_0820222/RUN.md).

## 9. Files and docs that will change

`internal/gateway/missions*.go`, `tool_orchestrator.go`, `toolkit_*.go`, `deploy/toolkits/*.json`, `admin_ui.go` `configSchema`,
`docs/features/*`, `docs/files/mcp-toolkits.md`, `docs/configuration` for the new `GATEWAY_*` settings, `docs/SECURITY-LOG.md` per slice.

## 10. Slices and order

| Slice | Content | Depends on |
|---|---|---|
| X0 | this design + ADR-022 | |
| X1 | tool orchestrator (parallel reads, cache, loop detection, budgets, menus) and tool ledger; stats shared with the toolkit thread | agent runs |
| X2 | *toolkit thread:* T4 `test-runner`, `lang-tools`, `git_commit`; model access to sandbox tools with per-call approval (agent runs 2026-11-10; MCP exec sessions 2026-11-17, [remote-mcp-endpoint.md](remote-mcp-endpoint.md#exec-sessions-sandbox-tools-with-approvals); `git_commit` still needs a design). Autopilot verifies with its own gateway-run checks, so it does not wait for this | #107 |
| X3 | mission engine core (state machine, caps, store, events, kill switch, `/v1/experimental`) + Auto Improve + proposals | X1 |
| X4 | Autopilot: task board, cycles, acceptance checks, dossier | X3 |
| X5 | Go gateway: admin operator switches/kill; Next.js project page Experimental section (toggles, status, tools, stats, proposals, approvals) | X3 (stub ok), X4 |
| X6 | decentralized: protocol types and vectors, TS gateway Auto Improve (model-only, needs no tools), React Experimental page; Autopilot there waits until the TS gateway has tools | X3 |
| X7 | `web-fetch`, `mcp-bridge` (`repo-map` is the toolkit thread's) | X1 |

Slices after X1 are independent enough to run in parallel PRs (X5 starts with a read-only dashboard against X3's API). Each ends with its
tests, docs, CHANGELOG and SECURITY-LOG entries.

## 11. Open questions (recommended answer applied meanwhile)

| # | Question | Recommended (applied) |
|---|---|---|
| O1 | Should an owner be able to grant standing approvals (e.g. "approve `write_file` under `src/`, up to 20 per mission")? | **No in v1.** Every write waits for a person. Revisit after X4 shows how often approvals block. |
| O2 | May Auto Improve use the public network? | **Off**; separate opt-in per project (`resource_scope: public`), scope summary only. |
| O3 | Autopilot on the decentralized TS gateway? | **Later**: Auto Improve first (needs no tools); Autopilot when that gateway has a tool runner. |
| O4 | Add a Go `mcp-bridge` with an external MCP SDK? | **No SDK**; hand-written minimal client for the listed servers; decide in X7. |
| O5 | One mission per project or several? | **One active mission per project and kind** in v1. |
