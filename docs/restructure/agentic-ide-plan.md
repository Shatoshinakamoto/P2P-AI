# Plan: an agentic IDE for the network (P2P-AI IDE)

* **Status:** plan, nothing built (2026-11-17). Requested by Pheonix on 2026-11-17. The four choices in section 10 are
  Pheonix's to make before any code is written; the recommended answer is marked in each.
* **Related:** desktop app redesign (`docs/restructure/desktop-visibility-and-redesign.md`, PR #512),
  release shape ([README.md](README.md), ADR-025), TandemForge interop ([../features/tandemforge-interop.md](../features/tandemforge-interop.md),
  ADR-028), NAT traversal and discovery ([../features/nat-traversal-design.md](../features/nat-traversal-design.md), ADR-026),
  Autopilot and Auto Improve ([../features/autopilot-and-auto-improve.md](../features/autopilot-and-auto-improve.md), ADR-022),
  agent runs ([../features/agent-runs.md](../features/agent-runs.md)), Hermes spec ([../GO_FILE_AGENT_HERMES_API.md](../GO_FILE_AGENT_HERMES_API.md)).

## 1. Overview

Pheonix asked for our own IDE desktop agent app, aimed at using this network and still working with the TandemForge
network. In short:

* An end-user app, **not a volunteer**. It is what a person gets today by opening a gateway's web app, but with direct,
  agentic access, in the way Hermes or OpenClaw work: a chat prompt, chat history, and an agent that edits code.
* A real editor: open a folder as a workspace, see and edit code live, multi-file and multi-line edits, while chatting
  with the agent beside it.
* Look and feel of VS Code / VSCodium to save design time, but **Rust + React/TypeScript (Tauri), not Electron**.
* Fits neatly into that layout: on/off switches for **Autopilot** and **Auto Improve**; a list of **public gateways**;
  connect to a **local gateway**; or set a gateway **by hand**.
* As much shared, universal behaviour as possible across gateway languages and with TandemForge.
* Auto Train is **not** reachable from the IDE. Only a gateway's admin controls which clusters may run self-training.

What the IDE is not: it does not run Docker, hold a gateway admin key, approve nodes or offer compute. That stays in the
existing desktop app (Node and Gateway views). Porting the gateway's web admin pages into the desktop app is part of
the redesign in PR #512, not of this plan.

## 2. What exists to build on

| Piece | Where | What the IDE uses it for |
|---|---|---|
| OpenAI-compatible chat with inline tool use (`p2p` field) | every gateway; inline tools in the Go gateway | the model behind the chat panel |
| Agent runs (`POST /v1/agents/runs`, event stream, approvals) | Go gateway | server-side runs on a project's node copy |
| Projects, uploads, workspace sync and the delta back | Go gateway | sending the open folder to the gateway for missions |
| Missions: Autopilot and Auto Improve (`/v1/missions`, `PUT /v1/projects/{id}/experimental`, proposals, dossier) | Go gateway | the two status-bar switches and the Missions view |
| `GET /v1/experimental`, `GET /v1/toolkits`, `GET /v1/models` | Go gateway (models: every gateway) | finding out what this gateway can do, so the IDE hides what it lacks |
| Remote MCP endpoint (`/v1/projects/{id}/mcp`) | Go gateway | optional: other MCP clients see the same project tools |
| Signed discovery adverts, directories, latency probe | `decentralized/protocol`, `decentralized/directory`, Go gateway | the public gateway list |
| Email sign-in (`DGW_ACCOUNTS`) | decentralized gateway | signing in without pasting a key, where offered |
| Tauri 2 + React 19 + Tailwind 4 + Radix component copies (ADR-027) | `P2P-AI-Desktop` (PR #512) | the same UI kit and build setup |
| Chat, Autopilot, Auto Improve, approvals and diff preview pages | TandemForge `apps/desktop` (Tauri + React, Python backend) | ideas and wording; TandemForge has **no code editor** |

## 3. Proposed shape

```mermaid
flowchart LR
  subgraph IDE[P2P-AI IDE - Tauri app]
    UI[React UI: editor, explorer, chat, missions, network] -->|Tauri commands only| Core[Rust core]
    Core --> FS[Workspace: open folder, watcher, path confinement]
    Core --> Tools[Local tool host: read, search, edit as patches]
    Core --> Client[Gateway client: TLS, key from OS keychain]
    Core --> Disc[Discovery client: verifies signed adverts]
  end
  Client -->|chat completions, models| GW[(Gateway: local, public or manual)]
  Client -->|projects, sync, missions| GW
  Disc -->|GET /v1/adverts| DIR[(Directories)]
  GW --> Nodes[Nodes, incl. TandemForge nodes]
```

* **Rust core** owns every file, network and key operation. The web view never reads files or calls a gateway
  directly; it calls a short list of Tauri commands with checked arguments (same rule as the desktop app).
* **Editor:** Monaco, the editor component VS Code itself is built on (MIT). It brings multi-cursor and multi-line
  editing, find and replace across files, the diff editor, syntax colouring and VS Code key bindings.
* **Layout** copies the VS Code arrangement so people feel at home:
  * activity bar: Explorer, Search, Chat, Missions, Network;
  * side bar, editor tabs with splits, and a bottom panel for problems, the agent's log and test output;
  * status bar: the gateway chip (name, trust, latency), the model chip, an **Autopilot** switch and an
    **Auto Improve** switch, each with a hover hint, greyed out with the reason when the gateway lacks them.
* **Chat panel:** prompt, streamed answer, history per workspace (stored locally, searchable), "@file" and selection
  context, and every proposed edit shown as a diff that the user accepts or rejects, per file or per hunk.

## 4. Two ways the agent works

| | Interactive (chat) | Missions (Autopilot, Auto Improve) |
|---|---|---|
| Where the loop runs | in the IDE's Rust core | on the gateway (mission engine) |
| Where tools run | on the open folder, in the core | on the project's node copy |
| Model | gateway `/v1/chat/completions` | gateway picks per mission settings |
| Edits | patches shown in the diff editor; nothing is written before the user accepts | a change set comes back through workspace sync and is reviewed the same way |
| Needs | any gateway with chat | a Go gateway with `GATEWAY_AUTOPILOT` / Auto Improve on and the user's project there |

The interactive loop starts with read, search and patch tools only. Running commands (tests, a terminal) comes later
and only through an OS sandbox, reusing the host-runner work from ADR-028 phase 4.

## 5. Connecting to gateways

* **Local gateway:** finds `https://127.0.0.1:<port>` or imports a join file from the desktop app, and pins its
  local CA.
* **Public gateways:** reads the configured directories, verifies every advert's signature, id and expiry itself
  (directories are not trusted), probes latency, and lists name, models, trust level, whether it offers public access,
  and relay reach. Picking one asks for that gateway's key or an email sign-in where the gateway offers accounts.
* **Manual:** URL, optional CA file or pin, and a key. HTTPS only, except `http://127.0.0.1` for a dev gateway, which
  shows an **INSECURE — DEV ONLY** badge.
* Several saved gateways, one active per workspace. Keys go in the OS keychain, never in files or logs.

**TandemForge.** TandemForge nodes serve through P2P-AI gateways (ADR-028), so the IDE reaches that capacity through
any gateway without extra code. The IDE can also follow the same project and mission wording as TandemForge's app.
Talking straight to a local TandemForge backend as a second engine is possible later; it is listed as phase I6 and not
part of the first release.

## 6. Universal support

The IDE asks each gateway what it supports (`/v1/models`, `/v1/experimental`, `/v1/toolkits`; a 404 means "not
offered") and shows only what works. Chat and models work on every gateway language. Projects, missions and server
agent runs exist only in the Go gateway today; on others those parts are shown as "not offered by this gateway".
Closing that gap is gateway work, tracked separately.

## 7. How it is secure (threat model, brief)

| Threat (STRIDE) | Control | Reference |
|---|---|---|
| Spoofed public gateway or directory | verify advert signatures and ids in the core; TLS to the advertised URL; pin the CA for local and manual gateways | CWE-345, CWE-295, NIST SC-8 |
| Key theft from disk or logs | keys in the OS keychain; never logged; redacted in error text | CWE-522, CWE-532, NIST IA-5 |
| The model writes outside the folder or rewrites everything | path confinement to the open folder (no `..`, no symlink escape); patches only; user accepts each change | CWE-22, CWE-59, ASVS V12 |
| Prompt injection from files or tool results | tool output marked untrusted, never treated as instructions; no shell tool until the OS sandbox lands | CWE-77, OWASP LLM01 |
| Malicious content in the web view | strict CSP, no remote scripts, Tauri allow-list of commands, Monaco loaded from the bundle | CWE-79, CWE-94 |
| Elevation into admin powers | the IDE never stores an admin key; Auto Train has no control in the IDE | NIST AC-6 |
| Runaway agent loop | step, token and time caps per chat turn; missions keep the gateway's own caps | CWE-400, CWE-770 |

## 8. Phases

| Phase | Content |
|---|---|
| I0 | Clickable mockup (Design canvas, as R0 for the desktop app) for Pheonix's approval |
| I1 | Shell: open folder, explorer, Monaco tabs, save, search, settings; no network |
| I2 | Gateways: local, manual and public list; keychain; chat panel with history (no tools) |
| I3 | Interactive agent: read, search and patch tools on the open folder; diff review |
| I4 | Missions: sync to a gateway project, Autopilot and Auto Improve switches, Missions view, review of returned changes |
| I5 | Commands and tests through the OS sandbox; source control view |
| I6 | Optional: TandemForge local engine; VS Code / VSCodium extension sharing the same TypeScript client |

## 9. Dependencies (candidates, not added yet)

Monaco editor (MIT), Tauri 2 (already used), React 19, Tailwind 4 and Radix (already used by PR #512), Rust crates for
file watching (`notify`) and the OS keychain (`keyring`). Versions will be pinned and checked with `npm audit`,
`cargo audit` and OSV when phase I1 adds them. No live CVE check was run for this plan because nothing is added.

## 10. Decisions for Pheonix

| # | Question | Options | Recommended |
|---|---|---|---|
| D1 | What to base the editor on | (a) Tauri + React + Monaco with a VS Code-style layout; (b) fork VSCodium (Electron, monthly upstream merges); (c) a VSCodium / VS Code extension first; (d) fork a Rust-native editor (Lapce, Apache-2.0; Zed is GPL, not usable) | **(a)**. VSCodium cannot be turned into Tauri: its workbench and extension host need Electron and Node. Monaco is its editor core and gives the same editing feel. (c) stays as an optional add-on in I6 |
| D2 | Where the IDE lives | (a) new `P2P-AI-IDE/` app in this repo, sharing the desktop app's UI kit and a shared Rust client crate; (b) a third view in the existing desktop app; (c) add an editor to TandemForge's app | **(a)**. End users get a small app without Docker control or admin keys; volunteers keep theirs |
| D3 | Where the agent's tools run | (a) both: chat edits on the open folder locally, missions on the gateway; (b) gateway only; (c) local only | **(a)**. Live editing needs local files; Autopilot and Auto Improve already live on the gateway |
| D4 | How people sign in to public gateways | (a) a key per gateway, plus email sign-in where the gateway offers accounts; (b) also build self-serve sign-up in the Go gateway now | **(a)**. No new server work before the IDE exists; (b) can follow |

After the answers, the decisions go into `docs/DECISIONS.md` as a new ADR and phase I0 starts.

## 11. Limitations and known risks

* Monaco gives the editor, not the VS Code workbench or its extension marketplace. Extensions will not run in the IDE.
* Missions and server-side runs need a Go gateway; other gateway languages offer chat only until they catch up.
* A public gateway's operator can see the prompts and code sent to it. The IDE shows the gateway's trust level and a
  notice before the first request to a public gateway.

## 12. Test plan (when built)

Rust unit tests for path confinement (malicious paths, symlinks), advert verification with the shared vectors in
`decentralized/protocol/vectors/vectors.json`, and patch application; UI smoke tests; a real-window check on the PC;
`cargo audit`, `npm audit`, Semgrep and gitleaks. Every run archived in `HistoryTest/`.
