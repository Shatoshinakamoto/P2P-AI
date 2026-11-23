# Plan: what the desktop app shows, and a React + TypeScript redesign

<!--
  Purpose: the plan for (1) everything a volunteer and a gateway operator should be able to see happening in the
  background, mapped to the data the gateways and nodes already expose and the gaps, and (2) moving the desktop app's
  front end (P2P-AI-Desktop/app) to React + TypeScript with a modern design. Part of the restructure
  (docs/restructure/README.md); extends desktop-app.md. Nothing here is built yet.
  Trust boundaries it plans for: the webview and the Rust core (typed IPC); the core and the gateway admin API (admin
  key over HTTPS); the core and the node's loopback status server; the core and the Docker Engine (label-filtered);
  data written by other people (prompts, file contents, tool output, node-reported text) shown on screen.
  Controls planned: metadata-first activity feeds (no prompts or file contents by default, CWE-200, CWE-532), text-only
  rendering of anything a node or user wrote (CWE-79, ASVS V5.3), read-only views unless a typed command exists (NIST
  AC-6), bounded streams and rings (CWE-400, CWE-770), strict CSP with no remote content (ASVS V14.4).
-->

**Status:** plan, 2026-11-16. Asked by Pheonix on 2026-11-16 ("what other things can we include in the
desktop application ... then restructure it to a modern React TypeScript UI"). Pheonix answered the four decisions in
[section 6](#6-decisions-for-pheonix) on 2026-11-16 (ADR-027); the R0 mockup was approved the same day and R1 (the port) was finished and checked on the PC the same day; R2 started the same evening.
Back to the [restructure goals](README.md) and the [desktop app plan](desktop-app.md).

STUN / NAT traversal and TandemForge interoperability are planned in their own threads; this page only leaves room for
them (the **Network** page in section 3).

## 1. Overview

Today the app is one long page: role switch, folder, join file, options, Set up / Start / Stop / Status, a live setup
log, and for gateways the join files, node approvals and API keys (PRs #497, #505 to #511). It tells a volunteer
whether things are **running**, but not **what is happening**: which jobs ran, which tools a model called on this
computer, which files changed, what the gateway asked the node to do, what the network looks like.

Two goals:

1. **Visibility.** A catalog of everything volunteers and operators would want to watch (section 2), each item tagged
   with where the data already comes from and what is missing (section 4).
2. **Redesign.** Move the front end from hand-written DOM code (`main.ts`, 302 lines, 27 lines of CSS) to React +
   TypeScript with a component library, a sidebar, light and dark themes and real charts (section 5), in phases that
   never break the working app.

## 2. The visibility catalog

Legend for **Data**: **Have** = an existing route or file gives it today; **Part** = some of it exists; **New** = a
route, field or log must be added first. Section 4 lists the gaps.

### 2.1 What a volunteer (Node view) wants to see

| # | Item | What it shows | Data |
|---|---|---|---|
| V1 | **Now** card | Online / offline, gateway connected to, approved or waiting for approval, trust level, uptime | Part: node `/status` (`registered`, `mode`, `version`); approval and trust are only on the gateway |
| V2 | **Jobs on this computer** | Each job: time, kind (chat, embed, sandbox run, tool call), model, tokens in and out, ms, outcome. Never the prompt | Part: `/status` `counters`, `active_jobs`; no per-job list |
| V3 | **What the gateway asked** | Every signed command the node received (`run_inference`, `load_model`, `workspace_materialize`, `workspace_tool`, `run_job`, ...) with outcome and the refusal reason when the node said no (policy, overload, digest) | **New**: node activity ring (gap G1) |
| V4 | **Tool calls (MCP toolkit)** | Each `fs-workspace` tool call on this machine: tool, path, read or write, bytes, ms, outcome; filter by project | **New**: G1 (the node runs the toolkit but keeps no list) |
| V5 | **File changes** | A git-style list of files created, changed, moved and deleted in each workspace copy on this machine, with + and - line counts and a diff on click | Part: `workspace_diff` and snapshots exist per project; nothing per node, nothing live (G2) |
| V6 | **Sandbox and process sessions** | Runs and long-lived sessions in the sandbox runner: image, command name, exit code, CPU and memory used, time; "no network" badge | Part: sandbox runner logs; `/v1/sandbox/info`; no list (G1) |
| V7 | **Network traffic out** | The egress and web-tool log lines (kind, host, outcome, bytes, ms) as a table, and the refused ones highlighted | Have: egress proxy log lines (one per request), read through Docker logs |
| V8 | **Models** | Models loaded, size on disk against the disk quota, last used, pulls in progress, digest check results | Part: `/status` `loaded`; `/api/ps`; quota in config |
| V9 | **This computer** | CPU, RAM, GPU, VRAM, temperature against the limits the volunteer set (`max_gpu_util_pct`, `max_ram_util_pct`, ...), as small live charts, plus "paused because hot / busy" events | Part: `/status` `hardware`; current readings are measured at command time but not exposed (G3) |
| V10 | **Isolation checks** | The last isolation probe at start (sandbox has no network, VM has no way out), with pass or fail and the time | Have: start-up probe output in container logs (`deploy/volunteer`) |
| V11 | **Contribution** | Jobs and tokens served per day and per week, time lent, a simple history chart | **New**: the node's counters reset on restart (G4) |
| V12 | **Containers** | Every container of our Compose project: state, health, image digest, restarts, CPU and memory; logs per container, searchable | Have: Docker Engine API, label-filtered (desktop-app.md section 5) |
| V13 | **Updates** | Running version against the newest release, what changed, one Update button | **New**: release manifest read by the app (restructure step 8) |
| V14 | **Notifications** | Tray or OS notification for: approved, revoked, a container crashed, a refused command, an update | Built from the items above |

### 2.2 What a gateway operator (Gateway view) wants to see

| # | Item | What it shows | Data |
|---|---|---|---|
| G-1 | **Overview** | Nodes online, jobs running, tokens per hour, error rate, p50 and p95 latency, top models | Have: `GET /v1/status`, `/v1/admin/usage/history`, `/metrics` (with `GATEWAY_METRICS_TOKEN`) |
| G-2 | **Live jobs** | Newest 100 jobs: state, stage, model, tier, progress, ETA, key id; a timeline per job | Have: `GET /v1/admin/jobs` |
| G-3 | **Nodes** | Approve, revoke, limits, trust, drain, quarantine; hardware, models, speed, failure rate | Have: `/v1/admin/nodes/*`, `/v1/status`; approve and revoke already in the app |
| G-4 | **Why this node?** | The scheduler's explanation for a model: every candidate's score and every excluded node with its reason | Have: `POST /v1/admin/scheduler/explain` |
| G-5 | **Agent runs** | Each run: steps, the model's tool calls with arguments (shortened), results (marked untrusted), approvals waiting; replay of the event log | Have: `/v1/agents/runs`, `/v1/agents/runs/{id}/events` (SSE) |
| G-6 | **Toolkit calls** | Per tool: calls, ok, errors, refusals, approvals, time; the last 100 calls | Have: `GET /v1/toolkits/stats` |
| G-7 | **Projects: history** | A git-style log of each project's versions: who committed (key id), when, from where (editor, agent run, node sync), files added, changed and deleted, with diffs; snapshots and restores in the same timeline | Part: `/workspace/commit`, `/snapshots`, `/restore`, `workspace_diff`; no list of versions (G5) |
| G-8 | **Missions and task board** | Autopilot missions with their acceptance checks, and the task board per project | Have: `/v1/missions`, `/v1/missions/stats`; task board through the context pool tools |
| G-9 | **Models** | The live catalog, which nodes hold which model, pulls in progress, digest results | Have: `/v1/admin/models/catalog`, `/api/ps`, `/api/pull` results |
| G-10 | **Users and keys** | Keys, limits, quotas, usage per key; edit limits (open follow-up) | Have: `/v1/admin/keys`, `/v1/admin/usage`, `/v1/admin/plans` |
| G-11 | **Audit log** | Every admin change and every refused admin request: time, method, path, key id, address, status (open follow-up) | Have: `GET /v1/admin/audit` |
| G-12 | **Security events** | Failed sign-ins and refused keys (rate), refused node envelopes, digest mismatches, quarantined nodes, enrollment attempts | Part: `/metrics` auth failures, audit refusals; node refusals are not reported upstream (G6) |
| G-13 | **Network and federation** | Map of hubs, clusters, member gateways and nodes; discovery adverts; later the STUN / relay path each node uses | Have: `/v1/admin/federation*`, `/v1/admin/discovery`, the network map data; STUN path from its own thread |
| G-14 | **Settings** | The gateway's settings with help text, validated before saving; presets | Have: `/v1/admin/config/schema`, `/v1/admin/config/validate` |
| G-15 | **Request log** | The access log (request id, key id, route, status, ms) searchable, to answer "what happened to request X" | Have: structured access log (`GATEWAY_LOG_FORMAT=json`) read from the gateway container's log |
| G-16 | **Experimental** | Self-training paused or running, experience shared, other opt-in features and their switches | Have: `/v1/experimental*`, `/v1/admin/experimental/*`, `/v1/admin/self-training/*` |

### 2.3 For both roles

* **Developer panel** (already planned): the exact Compose command, resolved settings with secrets masked, image
  digests, versions, and a redacted diagnostics file.
* **Global search** (Ctrl+K): jump to a page, a job id, a request id, a node, a project or a file.
* **Timeline**: one merged, filterable stream of everything above for the last hour or day ("what happened while I was
  away"), each row linking to its page.
* **Plain-language explanations**: every refusal or error code shown with one sentence on what it means and what to do,
  from the troubleshooting tables in the feature docs.

## 3. Pages and navigation

A left sidebar with the role switch at the top. Pages depend on the role (`node`, `gateway`, `both`):

| Page | Node | Gateway | Items |
|---|---|---|---|
| Home | yes | yes | V1, V9, V11 or G-1, recent timeline |
| Activity | yes | yes | V2 to V7 or G-2, G-5, G-6, G-15; one table with tabs and filters |
| Files and history | yes | yes | V5 or G-7 |
| Models | yes | yes | V8 or G-9 |
| Nodes | | yes | G-3, G-4 |
| Users and keys | | yes | G-10 |
| Network | yes | yes | G-13; the node's own gateway link and, later, its STUN / relay path |
| Security | yes | yes | V10, V7 refusals, G-11, G-12 |
| Containers and logs | yes | yes | V12, developer panel |
| Setup | yes | yes | today's page: folder, join file, options, Set up, Start, Stop, Update, live log |
| Settings | yes | yes | app theme, notifications; G-14 for gateways |

## 4. Gaps: what must be added outside the app

| Gap | What | Where | Why it is needed |
|---|---|---|---|
| G1 | **Node activity ring**: `GET /activity` on the node's loopback status server: the last N (default 500) commands and tool calls, each `{time, command, tool?, path?, project?, outcome, code?, ms, bytes?}`. No prompts, no file contents, no tokens or keys | NODE-SPEC section 9 and the five nodes (Go first, as the only node with workspace tools today) | V2 to V6; the volunteer cannot see what the gateway asks of their machine today |
| G2 | **Live file changes per workspace copy**: the node adds `changed` events to the activity ring after each write tool, and the app calls `workspace_diff` through the gateway for details | Go node; uses existing `workspace_diff` | V5. **Built 2026-11-17** as a persistent per-copy history instead of activity rows: NODE-SPEC 9.2, `GET /changes` on the Go node ([run](../../HistoryTest/runs/2026-11-17_130005Z_node-go_b21c1a0/RUN.md)) |
| G3 | **Current readings in `/status`**: `cpu_util_pct`, `gpu_util_pct`, `ram_util_pct`, `temp_c` and the limits, as the node already measures them for admission | NODE-SPEC section 8 and 9, five nodes | V9 charts and "paused because hot" |
| G4 | **Persistent contribution counters**: daily totals in an owner-only file next to `node.json` | Five nodes, or the app keeps them by sampling `/status` | V11 survives restarts |
| G5 | **Project version history**: `GET /v1/projects/{id}/workspace/versions` listing each version with key id, time, source (editor, agent run id, node sync), counts of added, changed and deleted files; and a version-to-version diff | Go gateway first | G-7, the git-style history Pheonix asked for |
| G6 | **Node refusals upstream**: count refused envelopes and policy refusals in the heartbeat so the gateway can show them | NODE-SPEC heartbeat, five nodes, gateways | G-12 |
| G7 | **Push instead of poll**: an admin SSE stream of jobs and audit events | Go gateway | Cuts polling of `/v1/admin/jobs` every 2 s; optional, polling works first |

The app works without any of these: each page shows what exists today and says "needs node 0.x or newer" where a gap is
not filled yet. Gaps G1, G3 and G5 give the most value; G4, G6 and G7 can wait.

## 5. The redesign: React + TypeScript

### 5.1 Stack (components decided by D1; the rest proposed)

| Part | Proposal | Why |
|---|---|---|
| UI framework | React 19 + TypeScript (strict) | Same as the web app (`P2P-AI-Web`, React 19.2), so admin components can be shared later |
| Build | Vite (already used) | No change to the Tauri setup |
| Styling | Tailwind CSS 4 (the web app uses 4.1.17) with design tokens as CSS variables | One look across the web app and the desktop app; light and dark through the same tokens |
| Components | Radix UI primitives with our own styled copies (the "shadcn/ui" pattern: the source lives in our repo) | Accessible menus, dialogs, tabs and tooltips without a heavy theme; we own and review the code |
| Icons | lucide-react (already in the web app) | One icon set |
| Routing | A small client router (TanStack Router or React Router in memory mode) | No server; pages from section 3 |
| Data | TanStack Query over typed Tauri commands and Tauri events | Caching, polling intervals, retries and loading states without hand-written code |
| Tables | TanStack Table with row virtualisation | Logs and activity can hold thousands of rows |
| Charts | A small chart library (uPlot or Recharts), chosen in phase 2 | Live CPU, GPU and token charts |
| Tests | Vitest + Testing Library, Playwright against a mocked IPC layer | As planned in desktop-app.md section 8 |

Each library is added in the pull request that needs it, pinned exactly, with lockfile integrity hashes and an
`npm audit` / `osv-scanner` result archived in HistoryTest. None is added by this plan.

### 5.2 Look and feel

* Left sidebar with icons and labels, collapsible; role switch and connection state at the top; version at the bottom.
* Cards with one number and a sparkline on Home; tables everywhere else, with sticky headers, filters and search.
* Light, dark and "follow the system" themes; one accent colour; status colours (ok, warning, error, info) checked for
  contrast (WCAG 2.2 AA) in both themes.
* System font stack, bundled (no remote fonts, the CSP forbids them).
* Empty states that explain what will appear and why it is empty now; every error explained in one sentence.
* Keyboard first: Ctrl+K search, arrow keys in tables, visible focus.
* Responsive down to a small laptop window (1024 × 640).

### 5.3 How the code is arranged

```
P2P-AI-Desktop/app/src/
  main.tsx            app entry, theme provider, query client, router
  ipc/                one typed wrapper per Tauri command; zod (or valibot) checks every answer from the core
  pages/              one folder per page in section 3
  components/ui/      the styled Radix copies (button, dialog, table, tabs, tooltip, ...)
  components/         shared pieces: StatusPill, Sparkline, LogView, DiffView, Timeline
  model.ts            today's pure logic, kept and tested as it is
  styles/             Tailwind entry and design tokens
```

The Rust core keeps every rule: React only calls typed commands. New read commands (activity, metrics, history) are
added to `p2p-desktop-core` with the same allow-list checks as today.

### 5.4 Phases

| Phase | What | Done when |
|---|---|---|
| R0 | Decisions (section 6), a clickable mock of Home and Activity in both themes for Pheonix to look at | Pheonix approves the look. **Done 2026-11-16**: Pheonix asked for every original control to be in it, then approved ("this looks right") |
| R1 | **Port only**: React shell, sidebar, themes; today's features moved one to one into Setup, Nodes, Users and keys; no new features | Every PC check that passes today still passes (dk6-style run); `model.test.ts` unchanged and green. **Built 2026-11-16** ([feature page](../features/desktop-app.md)): cloud checks, the UI smoke test, the PC build and the real PC window all pass ([PC run](../../HistoryTest/runs/2026-11-16_164000Z_desktop_93ba9bd/RUN.md)). **R1 done** |
| R2 | **Pages on data that exists**: Home, Containers and logs (Engine API), the gateway pages G-1 to G-16 that need no gap, the audit log page and key limit edits (open follow-ups), live log for Start | PC run per page; Playwright on the mocked IPC. **Started 2026-11-16**: Containers and logs, Gateway overview (G-1), Live jobs (G-2), Audit log (G-11), Toolkit calls (G-6), Model catalog (G-9), live Start log and the Home fix are built and pass in the cloud ([run](../../HistoryTest/runs/2026-11-16_225735Z_desktop_cfaf0c2-2/RUN.md)). Key limit edits (G-10) done 2026-11-17 with a new Go gateway route `PATCH /v1/admin/keys/{id}`. Slice 3 done 2026-11-17: Why this node? (G-4), Missions (G-8), Federation (G-13, hub, member link and discovery; no map yet), Gateway settings (G-14, reference and check; saving later) and Experimental (G-16, state only) ([run](../../HistoryTest/runs/2026-11-17_004454Z_desktop_32443b5/RUN.md)). G-5 Agent runs done 2026-11-17 with a new Go route `GET /v1/admin/agents/runs`, and G-14 saves checked settings to the setup's `gateway-settings.env` ([run](../../HistoryTest/runs/2026-11-17_020224Z_desktop_c226d6f/RUN.md)). Open: replaying a run's event log, a federation map |
| R3 | **Node gaps**: G1, G3 in NODE-SPEC and the Go node, then V2 to V6 and V9 pages; the other four nodes follow with conformance tests | Go node PC run; spec vectors for the new fields. **Started 2026-11-17**: G1 in NODE-SPEC 9.1 and the Go node (`GET /activity`, metadata only; tool calls are workspace_tool rows, so V4 comes from the same list), the Models page (V8, no gap needed) and the Activity page (V2/V3) are built and pass in the cloud ([Go run](../../HistoryTest/runs/2026-11-17_071021Z_node-go_b9edb73/RUN.md), [desktop run](../../HistoryTest/runs/2026-11-17_071131Z_desktop_b9edb73/RUN.md)). Live node-stack check on the PC passed 2026-11-17 ([run](../../HistoryTest/runs/2026-11-17_085719Z_desktop_4a3de49-2/RUN.md)). Security page (V10 isolation check on request, V7 outgoing and refused requests) built 2026-11-17 ([run](../../HistoryTest/runs/2026-11-17_090854Z_desktop_412d9d9/RUN.md)); its probe and egress parsing checked on real PC output ([run](../../HistoryTest/runs/2026-11-17_124343Z_desktop_2c13468/RUN.md)). Open: G3 readings, V5/V6, the other four nodes |
| R4 | **History**: G5 on the Go gateway, the git-style Files and history page | PC run with a real agent run changing files. **Files and history page built 2026-11-17** on the node's file history (G2, NODE-SPEC 9.2) ([run](../../HistoryTest/runs/2026-11-17_130550Z_desktop_ac6eb53/RUN.md)); PC run with a real agent run changing files passed 2026-11-23 ([run](../../HistoryTest/runs/2026-11-23_032033Z_desktop_901474c/RUN.md)); G5 is open |
| R5 | Timeline, notifications, global search, G4, G6, G7 | |
| R6 | Network page with the STUN / relay path once that thread lands | **Built 2026-11-17**: the node's gateway link and joined state, and the gateway map (hub, this gateway, member gateways, nodes by cluster); the relay and direct paths are on the Connectivity page (ADR-026 phase 5), linked from it ([run](../../HistoryTest/runs/2026-11-17_125123Z_desktop_f6b2b81/RUN.md), [real .env](../../HistoryTest/runs/2026-11-17_125247Z_desktop_f6b2b81/RUN.md)) |

Installers and signing (restructure step 8) can go before or after R1; they do not depend on the redesign.

### 5.5 Porting the website's admin controls (R2b, Pheonix 2026-11-17)

Pheonix asked to "slowly start porting" every admin control and display of the website (P2P-AI-Web, the frontend that
came with the gateway stack) into the app. Inventory of the website's admin side and where each item stands:

| Website page and control | Gateway route | In the app today | Plan |
|---|---|---|---|
| Network overview: **Rebalance** button | `POST /v1/admin/rebalance` | no | port (step 1), confirm first |
| Network overview: cluster **routing** select | website's clusters (`/api/clusters/{id}`), gateway `federation/clusters` | no | port with the federation controls (step 3) |
| Network overview: top models by tokens | `/v1/admin/usage` | heaviest keys only | add to Gateway overview (step 1) |
| Gateway: cluster status, distributed nodes, nodes, usage caps per key | status, usage, keys | yes (Gateway overview, API keys) | done |
| Decentralized network: recommendations, attach a node, federation, other gateways | `/v1/admin/federation`, `/v1/admin/discovery` | read-only (Federation page); join files | add recommendations (step 3) |
| Peers and model slots: **assign models**, **auto-assign recommended**, **remove** a node | website's own model-slot table; gateway equivalent `POST /api/pull` (load a model on chosen nodes), revoke | load a model: yes (Nodes page); revoke: yes | step 2 built; auto-assign stays with the gateway's own auto-provisioning |
| Federation writes: approve members, set a member's cluster, tokens, leave, hub, placement | `/v1/admin/federation/*` | yes (Federation page): approve, level, revoke, move, clusters, join tokens, leave | step 3 built; cluster relabel and the placement view not yet |
| Experimental: per-project Autopilot and Auto Improve flags, **start**, **pause**, **resume**, **cancel** missions, **accept**, **snooze**, **dismiss** proposals, **approve** or **deny** a step, completion dossier | `/v1/experimental/*`, `/v1/admin/experimental/enable` and `disable` | admin side yes: pause, resume, stop, dossier, missions switch (Missions, Experimental) | step 4 built; project switches, start, proposals and step approvals stay with the project's owner (the gateway refuses them to the admin key) |
| Self-training (auto-train) **pause** and **resume** | `/v1/admin/self-training/pause` and `resume` | yes (Experimental) | step 4 built; admin-only, as Pheonix set: auto-train is controlled only from the gateway's admin side |
| Users and caps: website accounts, default limits, disable, reset MFA; account MFA page | website's own database | no | stays in the website: these are website accounts, not gateway keys; the app manages gateway keys |

Progress: step 1 Rebalance plus node Drain, Quarantine and Ready **built 2026-11-17** (core `control.rs`; the Go gateway Step 4 checked in the real PC window 2026-11-17, 7 of 7 ([run](../../HistoryTest/runs/2026-11-17_075711Z_desktop_b34c26b/RUN.md)).
already had both routes). Top models **built 2026-11-17**: the Go gateway now counts tokens per model in its hourly history (`top_models` in
`GET /v1/admin/usage/history`, kept in Redis and the history file too) and the overview shows the ten heaviest.
Step 2 **built 2026-11-17**: the website's model slots are rows in the website's own database, not a gateway setting;
the gateway's equivalent is `POST /api/pull`, which loads a model on chosen attached nodes (each node checks its own
allow-list and the signed digest). The Nodes page has **Load a model on nodes** on it; removing a node is Revoke, which
was already there.
Step 3 **built 2026-11-17** (core `federation.rs`, Federation page): approve, change the level of, revoke and move member
gateways; make and delete clusters; make join tokens (written straight to an owner-only file, never shown) and revoke
them; leave a hub. Left for later: relabelling a cluster and the read-only placement view.
Step 4 **built 2026-11-17** (core `experimental_control.rs`, Missions and Experimental pages): pause, resume and stop
any mission, read an Autopilot mission's completion dossier, switch every mission off or on, and pause or resume idle
evaluations (admin-only, as Pheonix set). The gateway gives a project's Autopilot and Auto Improve switches, starting a
mission, proposals and step approvals to the project's owner, editor or the run's own key, never to the admin key, so
those stay in the website and TandemForge.

Order: 1 rebalance and top models, 2 node model assignment, 3 federation controls, 4 Autopilot, Auto Improve and
self-training controls. Every write asks first (NIST AC-3), uses the admin key held in Rust, and goes to an allow-listed
route.

### 5.6 Later: internet-only environments (Pheonix 2026-11-17)

The Linux environments and the Windows VM should get a setting for **public internet access only**: they can reach
public addresses but not the LAN or the host machine. Today they have no network at all after setup (the Windows VM only
during its one-time prepare, and then Microsoft only). A design for later: an egress proxy per environment that refuses
private, loopback, link-local and the host's own addresses (the `--web` proxy's private-address block, CWE-918), off by
default, with an INSECURE note because jobs could then send data out.

## 6. Decisions for Pheonix

Answered by Pheonix on 2026-11-16 (decision cards in the project thread), each the recommended option. Recorded as
ADR-027 in [DECISIONS.md](../DECISIONS.md).

| # | Question | Answer | What it means |
|---|---|---|---|
| D1 | Component approach | **Tailwind 4 + Radix primitives, our own styled copies** (shadcn pattern) | Section 5.1; no full UI kit; the component source lives in `components/ui/` and is reviewed like our code |
| D2 | Where the volunteer's activity comes from | **A new loopback activity list on the node** (G1) | NODE-SPEC section 9 gets `GET /activity`; Go node first, then the other four with conformance vectors; no log parsing |
| D3 | Order of work | **Mockup, then port, then new pages** | R0 mockup for Pheonix to approve, R1 port with no behaviour change, then R2 onwards |
| D4 | How much content the activity shows | **Metadata only, diffs on click** | Tool, path, outcome, size, time; a volunteer can open diffs of workspace copies on their own machine; prompts are never shown |

Smaller choices (router, chart library, table library) are made in the pull request that needs them, with the reason
written there.

## 7. How it is secure

| Threat | Control | Reference |
|---|---|---|
| Prompts, file contents or secrets end up on screen, in screenshots or diagnostics files | Activity feeds carry metadata only (D4); the node ring never holds prompts, file contents, tokens or keys; diagnostics redacted | CWE-200, CWE-532, NIST AU-9 |
| Text written by a node, model or user runs as script in the webview | React renders text only; no `dangerouslySetInnerHTML`; diffs and logs rendered as text; strict CSP, no remote content | CWE-79, ASVS V5.3, ASVS V14.4 |
| A malicious or broken node floods the app | The node ring is bounded (500 rows), each field length-capped; the core caps every answer it reads (as the Node Manager does: 2 s, 256 KiB) and checks it against a schema | CWE-400, CWE-770, CWE-20 |
| The new `/activity` route leaks to the network | Loopback only, like the rest of the status server (NODE-SPEC section 9 refuses non-loopback); read only | NIST AC-6, SC-7 |
| A page triggers an admin action by mistake | Read pages are read only; every action is a typed core command with confirmation for anything that removes or revokes | NIST AC-6, CWE-352 (no web forms reach the gateway directly) |
| Version history shows who did what but can be faked | Version source and key id are written by the gateway, never taken from the client | NIST AU-3, AU-10 |
| New UI libraries bring vulnerable code | Exact pins, lockfile hashes, `npm audit` and `osv-scanner` in CI, a small set of maintained libraries | NIST SSDF PW.4, SP 800-161, SLSA |

Following these controls does not by itself make the app compliant with any framework; that needs an assessment.

## 8. Dependencies

None added by this plan. Section 5.1 lists the candidates; each will be pinned and checked (npm audit, osv-scanner,
GitHub Advisory Database) in the pull request that adds it, and listed in `docs/features/desktop-app.md` with its
version and check date.

## 9. Limitations and known risks

* Node-side items (V2 to V6, V9) need node changes in five languages; until each language has G1 and G3, its volunteers
  see less. The app says so on the page.
* Docker log reading on Linux needs Docker socket access, which is root-equivalent (desktop-app.md section 5).
* Gateway history and audit are per replica and in memory on the Python, TypeScript and Rust gateways
  (gateway-admin-gui.md section 14); the app shows "this replica only" where that is the case.
* The packaged Linux app still cannot be built in the cloud (no webkit2gtk); window checks stay on the PC.

## 10. Test evidence

Plan only; no code changed. Link check of this page and the restructure goals page, 2026-11-16, pass
([run](../../HistoryTest/runs/2026-11-16_151549Z_docs_86dc692/RUN.md)).
