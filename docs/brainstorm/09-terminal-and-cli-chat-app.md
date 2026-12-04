# 09 · The terminal and the command line: chat that works with no interface at all

<!--
  Purpose: design the "text only" ways to use P2P-AI that an IDE does not need and a desktop does not need —
  a terminal chat application (the Claude Code / Kiro-style loop: you type, it edits, tests, commits and reports)
  and a thin command line for scripts, CI, agents and people who want a single text pipe. Both are additive
  surfaces over the same gateway contract the desktop app and the IDE already use.
  Part of the Brainstormed.md notebook.
  Trust boundaries touched (when built): the user's terminal (local, untrusted typing), the shell the tool runs in
  (the most dangerous surface in the product: arbitrary code, credentials, the host's filesystem), the gateway
  (signed job, trust level, project copy), the model's tool output (untrusted), any remote gateway or MCP server.
  Status: brainstorm 2026-12-03, proposed. Nothing here is built. The only existing reference is the deliberate
  deferral in docs/restructure/agentic-ide-plan.md ("Running commands (tests, a terminal) comes later and only
  through an OS sandbox").
-->

## 1. What exists today

| Piece | What it is | Gap |
|---|---|---|
| The IDE (P2P-AI-IDE, `docs/restructure/agentic-ide-plan.md`) | An editor with an agentic loop: read, search, patch. Commands and a terminal are **explicitly later** and only inside an OS sandbox (line 104) | No terminal-only client. Every surface asks for a window. |
| The desktop app (P2P-AI-Desktop / `docs/restructure/desktop-app.md`) | A Tauri app: node, gateway, status, logs, pages (section 3 of `desktop-visibility-and-redesign.md`) | No chat UI in it. Chat is the IDE's and the web app's job. |
| The web app (`P2P-AI-Web`) | Chat, projects, admin pages | Browser only: no file editing, no shell. |
| `commands/p2pai.md` (the CLI) | A **gateway and node admin command line**: statuses, keys, join files, config, logs | Not a chat app. It manages the network, not a conversation. |
| The SDKs (`docs/features/client-sdk-go.md`, `-python`, `-typescript`) | Typed clients for the gateway API | Already give any language a one-line chat loop. A CLI would mostly polish this. |
| Agent runs and missions in the gateway | Server-side loops with tool calls and workspace sync | No human in the loop: they run unattended. |

So the capability is close to assembled; what is missing is the **shape**: a text-only client that behaves like the
people expect from Claude Code, Kimi Code and friends, without a window, and without pretending to be an IDE.

## 2. Two surfaces, one engine

```mermaid
flowchart LR
  T[Terminal chat: TUI / plain stdin<br/>D23] --> C[Gateway client<br/>same signed auth, same tools]
  S[Command line: p2pai chat<br/>D23, D24] --> C
  C --> GW[(Gateway)]
  GW --> N1[Node: project copy]
  GW --> N2[Node: sandbox tools]
  C -->|optional| IDE[Same project files as the IDE<br/>workspace sync]
  C -->|optional| IDE2[Same project files as the desktop app]
```

* **One client, two presentations.** A TUI (interactive, editor-style, streaming, diff view, undo) and a
  non-interactive mode (`p2pai chat -m qwen2.5:7b -f task.md --json`). The same binary, the same configuration
  file, the same `--json` output for scripts.
* **The gateway is still the only router.** Nothing new can reach a node directly; a terminal client gets a
  signed job through the gateway exactly like the IDE does. That keeps trust levels, quotas and audit intact.
* **Projects, not just chats.** A chat bound to a project version gets the workspace copy and returns changes
  through the existing `workspace_delta` path, so a terminal run and an IDE run can share one folder.
* **The loop is the same loop.** `read → search → patch → run test → fix → commit`. Every step is an event the
  gateway already records; the terminal client only renders it.

## 3. D23: the terminal chat application (the "Claude Code loop, but text")

The owner's description: the user should not have to use any interface except typing the model. The terminal is
the most literal version of that, and the most useful for scripting and CI.

### 3.1 What the loop does

| Step | Behaviour | Existing mechanism it reuses |
|---|---|---|
| Read | `read`, `grep`, `glob` over the open folder, bounded by the working-set budget (D9) | workspace tools in agent runs |
| Plan | a short plan shown before the first edit (or behind `--no-plan`) | the central plan (D10) |
| Patch | a diff the user can reject; the tool does not write before the plan is accepted in interactive mode | patch/apply workflow in the IDE |
| Act | run the test or command the agent asked for, in the sandbox, with a timeout and a output cap | tools node, sandbox (ADR-037) |
| Verify | the agent runs the project's own checks; the loop stops on a real signal (tests, build, type check), not on the model's word | MP-5 post-prompt verify |
| Report | a final summary with the diff, the commands run, the pass/fail and the tokens spent | mission/agent-run records |
| Commit | optional, only when the project has git and the user allowed it | `git` from the sandbox, never from the host shell |

### 3.2 The rules that make it safe to type a command into a terminal

A terminal chat is the one place where a mistake costs the host itself, not just a file. These are not preferences:

1. **The sandbox is the default, not a flag.** The agent's commands run in a container or a namespaced child
   process on a project copy, as before (ADR-035). `--no-sandbox` exists, is printed in large text, and is
   refused for non-owner keys. This is the same rule as the IDE's later phase and the gateway's
   `hostCodeAllowed`.
2. **The working directory is the project, and nothing else.** No `cd` to `/`, no reading `~/.ssh`, no
   environment dump. Paths outside the project are rejected before they reach a tool (CWE-22).
3. **Commands come from a fixed vocabulary, not from raw text.** The model proposes a command from the tools the
   project declares (`pyproject.toml`, `package.json`, the `P2P-AI.md` presets); arbitrary shell is a separate,
   explicitly allowed mode. This is the "flow file" idea (ADR-035) reused as the policy source.
4. **Output is capped and scrubbed.** First N lines and N bytes per command, plus a secret filter over both the
   command and its output, because a build can print a key. Same discipline as the node's structured logs
   (`features/gateway-structured-logs.md`).
5. **Every action is auditable.** One line per command to the terminal (it is the user's own machine, so it is
   visible) and one line to the gateway audit log (NIST AU-2, AU-3), with the same correlation id as the web UI.

### 3.3 The text the terminal speaks

A plain stream plus a small machine-readable frame. This is what makes it usable in CI and by other agents:

* human mode: streaming text, `⏵` progress lines for tool calls, a final `diff --git` block and a summary;
* `--json`: one JSON object per event (`start`, `tool_call`, `tool_result`, `token`, `finish`) so a wrapper can
  parse it;
* `--no-color` and `--plain` for logs and CI;
* exit codes: `0` success, `1` the model finished with a failing check, `2` the user stopped it, `3` a tool or
  policy error, `4` a network or auth failure. CI keys off these, not off text.

The prompt itself stays one text line or a file (`-f`), which is what "the user should not have to use any UI"
means in practice: `p2pai chat -f task.md` is the whole interface.

## 4. D24: the command line as a first-class surface (`p2pai chat`)

A separate command-line **chat**, not the admin CLI. Different binary, different job:

| `p2pai` (admin, exists) | `p2pai chat` (new) |
|---|---|
| talks to one gateway as an operator | talks to a gateway as a user/contributor |
| keys, nodes, approvals, join files | a project, a conversation, a tool loop |
| `--json` for automation | `--json` for automation **and** a human TUI |
| needs admin scope | needs a user key or a session; scopes checked server-side |

It reads the same config the desktop app writes (so a volunteer who set up the desktop can just run `p2pai chat`),
and it can be a sub-command (`p2pai chat`) rather than a new binary. Keeping one binary matters: two CLIs drift.

```mermaid
flowchart TD
  A[p2pai chat] --> B{config?}
  B -->|none| C[ask: gateway, project, model]
  B -->|found| D[load project version]
  C --> D
  D --> E[run loop: read, plan, patch, test, verify]
  E --> F{changes?}
  F -->|yes| G[show diff, ask or auto-commit]
  F -->|no| H[finish]
  G --> H
  H --> I[report: tokens, commands, files, exit code]
```

### 4.1 What it must not become

* Not a second IDE: no diff editor, no tabs, no file tree. A terminal shows text.
* Not a second gateway: it uses the gateway, it does not start one.
* Not a root-only tool: it runs as the user, with the user's permissions, and says so.
* Not a place where model output becomes a shell command silently. Model output is a **proposal** that the loop
  executes inside the sandbox, exactly as the IDE will.

## 5. Why this is a good use of the same work

* **It is the smallest client that proves the architecture.** If the gateway, workspace sync, tools and the audit
  log serve a text loop correctly, they will serve a GUI correctly. The terminal is the cheapest end-to-end test
  of the product.
* **It is where the "text only" goal is literally met.** The owner's rule — no interface beyond texting — is
  satisfied by a terminal that only ever prints text and reads text.
* **It is the automation surface.** CI, cron, a pre-commit hook, another agent, a kiosk: all of them want
  `p2pai chat --json`, not a browser.
* **It shares the cost with the IDE.** Same client library, same tools, same project semantics. The IDE gets the
  terminal as a plugin view later; the desktop app gets it as a tab (D24's second half).

## 6. Security

| Threat | Control | Reference |
|---|---|---|
| The agent runs a destructive command on the host | Sandbox by default (container/namespace), project copy only, fixed command vocabulary, `--no-sandbox` refused for non-owner keys | OWASP LLM06, CWE-94; NIST AC-4, AC-6 |
| A tool result or model output is a prompt injection that escapes the loop | Tool output framed as untrusted data; the loop cannot escalate its own trust level; the user approves any command outside the vocabulary | OWASP LLM01, LLM02 |
| Secrets leak into the terminal or the log | Secret filter on commands and output; no environment dump; `--json` never includes keys; redaction before the audit log | CWE-200, CWE-532; NIST IA-5 |
| A malicious project drives the loop | Project files are untrusted: the `P2P-AI.md` presets are parsed, not executed, and a repo can request a tool but not grant one | OWASP LLM01, CWE-94 |
| Running the same command in CI destroys the build | Per-run budget: wall time, output bytes, retries; a failing check is a non-zero exit, not a hang | CWE-400, CWE-770 |
| Someone else's key is used from your terminal | Key in the OS keychain or an env var the user chose; never written to the project; `--print-config` shows source, not value | CWE-522; NIST IA-5 |

## 7. Experiments

| # | Experiment | Success evidence | Guardrail |
|---|---|---|---|
| 1 | `p2pai chat` on a 50-file repo vs the IDE loop on the same task (fix one seeded bug) | Same pass rate; ≥ 30 % fewer tokens (no browser/IDE overhead) | Sandbox only; same project version |
| 2 | `--json` parsed by a CI script with a failing test | Exit code `1`, one machine-readable event per step, no secrets in the stream | Secret filter on every event |
| 3 | Terminal loop vs `--no-sandbox` on a disposable VM | Host unchanged after a malicious prompt; only the project copy changed | Disposable VM; no network egress or allow-listed only |

## 8. What this changes in code

* `P2P-AI-Gateways/Go` — nothing new if the client talks to the existing gateway API; the work is the client
  (`P2P-AI-Clients` or a new `p2pai` module) plus the terminal renderer.
* The tools node and sandbox stay the enforcement point (ADR-037, ADR-035). The terminal client never gets a
  bypass.
* The `P2P-AI.md` flow file becomes the command vocabulary for both the IDE and the terminal (one policy source).
* Docs: a command page for `p2pai chat` (`docs/commands/p2pai-chat.md`) with every flag, exit code and example,
  per the project's command-documentation standard.