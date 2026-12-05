# 10 · The develop tab: one window, the whole developer's loop, with the desktop's calm

<!--
  Purpose: design the "develop" experience the owner asked for — a Claude Desktop-style window that feels like
  chat (the person types, the product works) but is also a real development environment: project and archive,
  planning and todo and goals and roadmap views, artifacts and prompt cards, the swarm and the P2P graph, the
  brainstorm/research split, and a first-class source-attribution and credits view. A reserved tab in the
  NEXUS Desktop / P2P-AI desktop now, a real app (IDE or ADE) later, per the owner's split.
  Part of the Brainstormed.md notebook.
  Trust boundaries touched (when built): the desktop webview <-> Rust core (typed IPC), the core <-> gateway admin
  API (admin key over HTTPS), the core <-> node loopback status server, third-party web content (rendered as
  untrusted), the contributor credit ledger, any scraping source.
  Status: brainstorm 2026-12-03, proposed. Nothing here is built. Today's desktop is a setup/status tool
  (docs/restructure/desktop-app.md); its redesign is docs/restructure/desktop-visibility-and-redesign.md.
-->

## 1. What exists today

| Piece | What it gives | What it does not give |
|---|---|---|
| NEXUS Desktop / P2P-AI desktop (`docs/restructure/desktop-app.md`, `desktop-visibility-and-redesign.md`) | Set up, start, stop, update; node and gateway status, activity, files, models, network, security, containers and logs, settings; a developer panel; drag-and-drop layouts; Simple vs Advanced display modes | No chat, no project workflow, no plan or todo or goals or roadmap views, no artifacts, no swarm view beyond status, no credits or source view |
| The IDE (P2P-AI-IDE, `docs/restructure/agentic-ide-plan.md`) | A code editor with an agentic loop (read, search, patch; tools later), a diff view, project/mission wiring to the gateway | It is a **separate app** (decision D2 in the plan), not a tab of the desktop; it has no chat-first surface |
| The web app (`P2P-AI-Web`) | Chat, projects, admin pages | Browser only: no filesystem, no shell |
| `docs/restructure/desktop-visibility-and-redesign.md` section 3 | The page list: Home, Activity, Files and history, Models, Nodes, Users and keys, Network, Security, Containers and logs, Setup, Settings | No "develop" page, no planning/todo/goals/roadmap page, no artifacts |
| `contributor-credits.md` | The contribution ledger: who ran which node, what it served, credits after 7 days | Not source attribution: it credits nodes, not authors of content or code |

So the pieces exist but are in **three different products** (desktop, IDE, web) and the develop experience — the
one window where the person thinks, plans and builds — does not exist yet. That is the gap this page fills.

## 2. D25: the develop tab, reserved now, built later

The owner's rule: keep the place reserved, build it when the rest is ready. The desktop already has a tab bar
and a layout system, so a reserved tab is cheap and proves the shell before the content exists.

```mermaid
flowchart LR
  D[NEXUS Desktop<br/>one window] --> T1[Chat / Ask<br/>text first]
  D --> T2[Develop<br/>reserved tab]
  T2 --> A[Archive: projects, sessions]
  T2 --> B[Plan: brainstorm / research, goals, todos, roadmap]
  T2 --> C[Build: editor loop, artifacts, prompt cards]
  T2 --> D2[Swarm: graph, slots, routing]
  T2 --> E[Credits: contributors, sources, what this cost]
  T2 -.->|later| IDE[P2P-AI-IDE as a view<br/>same project, same client]
```

* **Reserved now, real later.** The tab is present and says "coming with the develop app" rather than pretending
  to be built. No fake content, no dead buttons.
* **Same window, not a second product.** The desktop stays the volunteer's app (Docker, node, gateway). The
  develop tab is the person's work surface inside it when they are the one building.
* **The IDE is the sharp edge, the desktop is the calm edge.** When the IDE is ready (phase I6 and later), the
  develop tab can host it as a view — same TypeScript gateway client, same project, so the two never drift
  (the plan already shares one client package). The owner wants an IDE/ADE hybrid later, as its own app; the tab is
  the stepping stone and the place for the desktop's own developer features.
* **Text first.** Every panel can be driven by the terminal client (`p2pai chat`, page 09) with the same project
  and the same state. The GUI is a view of the same loop, not a second implementation.

### 2.1 The three views the owner named, and what each holds

| View | Holds | Source |
|---|---|---|
| **Archive / project and chat display** (the Claude Desktop layout) | Projects and their sessions, the current conversation, the archive of finished work, prompt cards saved from a conversation, artifacts produced by a run (files, diffs, images, audio, video) | The gateway's project and session records; the run's artifacts |
| **Planning and tracking** (FocusQueue-inspired) | Goals → milestones → tasks → agents, with one central plan every agent reads; todos, priorities, dependencies; the roadmap as the same tree at a higher level | The L3 CRDT board (D19, page 07) and the project plan (D10) |
| **Split research / brainstorm** | Two panes: what we know (research sources, past decisions, ADRs) and what we are trying (brainstorm ideas, experiments, the experiment queue). The person moves an idea from one to the other with evidence | `docs/brainstorm/*`, `docs/restructure/*`, `docs/DECISIONS.md`, the experiment queue |
| **Swarm and P2P** | The graph: volunteers, nodes, clusters (D17), shards, slots, routing, what is loaded, what is busy, trust and health | The gateway's cluster and node APIs, the activity ring |
| **Credits and attribution** | Who contributed (node contributions, `contributor-credits.md`) **and** whose work this is: the sources, repos and authors behind a result, with the AI-scraping policy of page 11 | The credit ledger; the source-attribution records built for page 11 |

The point of the split is that the same person can go from "I have an idea" (brainstorm) to "here is the plan"
(planning) to "here is the diff" (build) to "here is what it cost and who did it" (credits) **without leaving the
window**, and every one of those is a view of records the gateway already keeps or will keep.

### 2.2 The desktop's own features that make a tab possible

These already exist or are already planned and the tab inherits them:

* drag-and-drop customisable layouts and Simple/Advanced display modes (`desktop-visibility-and-redesign.md`);
* the developer panel and the live config plane;
* the node activity ring and the change feed (gaps G1, G2) — the "what happened" data the swarm view needs;
* the typed-IPC core: every panel is a command, every command is validated (the desktop app's security model).

What the tab adds on top is **content and state**: the project tree, the plan tree, the artifact list, the source
records, and the chat that drives them. None of it needs a new trust boundary beyond the ones the desktop already
has, except the source-scraping record store (page 11).

## 3. D26: an IDE/ADE hybrid, kept separate, with the tab as the front door

The owner wants an IDE **and** an ADE (agentic development environment) hybrid later, as its own app, with the
desktop's layout reserved now. Two honest designs:

| Option | Shape | Cost | Why it may be right |
|---|---|---|---|
| (a) The IDE becomes the hybrid | The P2P-AI-IDE grows an ADE layer: agent loop, approvals, artifacts, browser/preview, terminal, deploy | Reuses the editor; the ADE is a set of views over the same project | One app for people who live in code; the desktop stays for volunteers |
| (b) A separate ADE app | A second app, deeper: multi-window, its own editor, its own agent runtime, its own deploy targets | Two products, two update paths, two sets of bugs | Matches the owner's "IDE/ADE hybrid as a separate app" and keeps the desktop calm |

Recommendation: **(b) for the ADE, (a) for the IDE**, with the desktop's develop tab as the shared front door and
the same gateway client, project records and artifact store. The split is about who the app is for (a volunteer
who lends a machine vs. a developer who builds), not about which features exist. The hybrid is then "the IDE plus
the ADE's agent and preview windows, launched side by side", not "one app doing both badly".

### 3.1 The ADE window the owner described

* A **split** view: editor/terminal/agent on the left and right, or top/bottom, resizable, saved per project.
* An **artifact pane**: what the run produced, clickable, diffable, reopenable.
* A **preview**: a browser or a local server frame for a web project, with the agent able to say "reload" and
  the user able to click.
* A **prompt card**: the exact prompt, the model, the routing profile and the result, saved so it can be re-run
  or compared (the compare mode already in page 08).
* A **credits and sources** footer: what the run cost in tokens and money-equivalent credits, which sources and
  authors were used, and how to attribute them (page 11).

None of this needs a new protocol if the gateway keeps one run record per request with artifacts attached.

## 4. Security

| Threat | Control | Reference |
|---|---|---|
| The webview is the attack surface | Strict CSP, no remote content, no eval, typed IPC with an allow-list, secrets in the OS keychain (the desktop's existing model) | ASVS V5, V14; CWE-79, CWE-78, CWE-522 |
| A project file or node text is rendered as HTML | Everything a node, a project or a model wrote is text-only rendering; Markdown sanitised; no `innerHTML` for untrusted strings | CWE-79; OWASP ASVS V5.3 |
| A tab's admin actions are not authorised | Every action goes through the gateway admin API with the user's scope, server-side; the desktop never holds a master key | NIST AC-3, AC-6; the admin scopes in page 06 |
| Credits or source records leak someone else's private work | Per-project visibility; a source record is visible to the project's members and to the person who supplied it; no global index by default | NIST AC-4, CWE-359 |
| The develop tab becomes a second way to bypass the sandbox | It calls the same tools and the same sandbox; no dev-only bypass; the terminal's rules from page 09 apply verbatim | OWASP LLM06; NIST AC-4 |
| Layout state or user data is tampered with | Local layout is a user preference, not trusted for security; project and run data comes from the gateway, verified | CWE-345, CWE-20 |

## 5. Experiments

| # | Experiment | Success evidence | Guardrail |
|---|---|---|---|
| 1 | Reserved tab that opens the real desktop and shows "coming" — no dead buttons | A first-run reviewer can navigate every tab; the develop tab explains what is coming and how to reach the equivalent today | No fake actions |
| 2 | One project, one plan, one run: goal → task → agent → artifact, all five panels showing the same state | The same run id appears in Chat, Plan, Build and Swarm; no second source of truth | Same run record from the gateway |
| 3 | Develop tab vs the IDE on one task (fix a bug, run the test) | Equal result; the tab is at most 1.5x the tokens if it drives the same loop | Same project version, same sandbox |

## 6. What this changes in code

* The desktop: one reserved route in the tab bar and one empty-but-honest panel; the layout presets already
  support it. No new protocol.
* The gateway: run records with artifacts and a source-attribution list (page 11) so the panels have something
  to show; the plan/todo/goals/roadmap tree is the L3 CRDT board (D19), not a new store.
* The IDE: the shared client package, so the tab and the IDE can show one run.
* Docs: `docs/features/desktop-develop-tab.md` when the tab is built, with the tab list, the views and the
  commands; this page is the brainstorm, the feature page is the build record.