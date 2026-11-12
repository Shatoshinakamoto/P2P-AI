# Shell-session toolkit (`process_*`, `session_close`)

Added 2026-11-12. Go gateway, toolkit `shell-session` 0.1.0, **experimental and off by default**
(`GATEWAY_SHELL_SESSIONS`). Step 4 of [node-net-compose-desktop-design.md](node-net-compose-desktop-design.md), gateway
half. The runner and node half is [sandbox-sessions.md](sandbox-sessions.md).

## 1. Overview

`run_command` and `run_tests` run a program to its end. To develop and test software a model also needs programs that
keep running while it does something else: a web server and a second process that calls it, a REPL or a debugger
driven through its input, a build in watch mode. The `shell-session` toolkit gives a model these six tools:

| Tool | Arguments | What it does | Class (approval in agent runs) |
|---|---|---|---|
| `process_start` | `argv` (1-64 strings), `cwd?` (relative), `timeout_s?` (1-1800) | Starts a program; the first call opens the session | `exec` (each call approved) |
| `process_read` | `proc_id`, `offset?`, `max_bytes?` (1-65536, default 16384), `wait_ms?` (0-5000) | The program's output after a byte offset; waits for new output up to `wait_ms` | `read` (no approval) |
| `process_write` | `proc_id`, `data?` (at most 4096 bytes), `close_stdin?` | Text to the program's input | `exec` (each call approved) |
| `process_stop` | `proc_id` | SIGTERM, then SIGKILL 2 s later | `read` |
| `process_list` | none | The session's processes | `read` |
| `session_close` | none | Ends the session: every process killed, the sandbox freed | `read` |

Everything runs in the **sandbox runner** of the node that holds the project's copy: no network, no host files, no
volunteer desktop, nothing left behind. Desktop Commander gives a model the same on the user's own computer; on a
volunteer's computer that would be a back door, so this toolkit is the sandboxed alternative.

## 2. How it works

```mermaid
sequenceDiagram
  participant M as Model (agent run) or client
  participant G as Gateway
  participant N as Node (Go)
  participant R as Sandbox runner
  M->>G: process_start {argv}
  Note over G: checks, approval in runs,<br/>session table entry, run slot held
  G->>N: signed session_open {session_id, wall_s, idle_s, workspace}
  N->>R: forwards (snapshot of the copy)
  G->>N: signed session_op {op: start, argv}
  R-->>G: {proc p1 running} (rebuilt from allow-listed fields)
  M->>G: process_read {proc_id: p1, wait_ms: 3000}
  G->>N: signed session_op {op: read}
  R-->>G: {data, next_offset, eof}
  M->>G: session_close (or the run ends)
  G->>N: signed session_op {op: close}
  Note over R: every process killed, workspace deleted
```

- **One session per project and scope.** The scope is the agent run (or Autopilot mission) that made the call, or the
  key for a direct call through `POST /v1/projects/{id}/workspace/tools/{tool}`. Two runs never share processes.
- **Opening.** The first `process_start` of a scope signs a `session_open` for the node that holds the project's
  copy, with a snapshot of the copy (as `run_command` uses), `wall_s` = the smaller of 1800 s and the runner's
  `max_session_s`, and `idle_s` 300. The gateway waits up to 90 s for the answer, then signs the `start`.
- **Holding the runner.** An open session holds the peer's run slot, so the gateway sends no `run_command`,
  `run_tests` or quality job to that node until the session ends; such a call gets `503` naming `session_close`.
- **Operations.** Each later tool call signs one `session_op`. A call waits 30 s plus its own `wait_ms` for the
  node, whose heartbeat (5 s by default) carries the command. One call per session at a time; a second one gets
  `409 tool_in_progress`.
- **Ending.** A session ends at `session_close`, when its agent run ends, at the runner's idle limit (the gateway
  frees the slot 15 s after it), at its wall clock, or when the node or its copy changed (then the next call says so
  and frees the slot). A runner answer `not_found` "the session ended (...)" frees it too. `session_close` without a
  session answers `{closed: false}`.
- **Availability.** The tools are listed only where the gateway has `GATEWAY_SHELL_SESSIONS=true` and the node of the
  copy offers sandbox workspaces and `sessions_v1` with `max_session_s` of at least 60 (Go node with runner 0.4.0).
  They are open to agent runs and direct calls, not to MCP sessions (no approval path there).

Files: `P2P-AI-Gateways/Go/internal/gateway/shell_session_tools.go` (tools, session table, timers, answer checks),
`node_workspace_sandbox.go` (shared copy and peer checks `sandboxCopyLocked`, `sandboxPeerLocked`),
`node_workspace_tools.go` (listing, gate on direct calls), `runs.go` (`sandboxCaps.Sessions`, `MaxSessionS`),
`agent_runs_exec.go` (sessions closed when a run ends), `config.go` and `admin_ui.go` (`GATEWAY_SHELL_SESSIONS`),
`deploy/toolkits/shell-session.json` (manifest).

## 3. How it is secure

| Threat | Control | Standard |
|---|---|---|
| A model runs code on a volunteer's machine without consent | off unless `GATEWAY_SHELL_SESSIONS`, `GATEWAY_WORKSPACE_TOOLS` and a `GATEWAY_EXEC` that covers the key; editor role; in agent runs every `process_start` and `process_write` waits for the owner's approval | NIST CM-7, AC-3, AC-6, CWE-862 |
| A process reaches the network, the volunteer's LAN or host files | processes run only in the runner (no network interface but loopback, non-root, read-only root, tmpfs workspace on a snapshot), never in the node's copy | NIST SC-7, CWE-918, CWE-250 |
| One run reaches another run's processes | one session per project and run (or key); session ids are random; the scope is set by the gateway, never by the model | NIST SC-4, CWE-639 |
| A process outlives its run | closed when the agent run ends, at idle (300 s) and wall (at most 1800 s) limits, by the gateway's timer and by the runner itself; close kills every process in the runner | CWE-404, CWE-613 |
| Hostile arguments | argv, cwd, proc ids, offsets, sizes, waits and data checked against allow-lists and bounds before anything is signed; argv is an array (no shell); a bad call reaches no node | CWE-20, CWE-78, CWE-22, CWE-400 |
| A node lies or answers for another session | answers rebuilt from allow-listed fields with bounded sizes; the session id must match; unknown error codes become `node_error`, unknown texts are replaced; the node is re-checked at each call (same attach, approved, trust level, origin) | CWE-345, CWE-209, NIST AC-4 |
| Output steers the model (prompt injection) | results carry `untrusted: true` and `verification: "self_reported"`; text is data for the model, never instructions | OWASP LLM01 |
| Sessions exhaust volunteers' runners or the gateway | at most 2 sessions per key and 32 per gateway; the run and per-key concurrency slots for each call; one call per session at a time; the runner's own limits (3 running, 16 started, 256 KiB ring) | CWE-400, CWE-770 |
| Logs leak programs or data | log lines carry key, project, session id, peer and outcome, never argv or data | CWE-532, NIST AU-3 |

Formal compliance needs an assessment; these are the controls applied.

## 4. How to use it

Operator of a Go gateway (Compose, `deploy/gateway/.env` or the root `.env`):

```bash
GATEWAY_WORKSPACE_SYNC=true
GATEWAY_WORKSPACE_TOOLS=true
GATEWAY_EXEC=admin          # or the keys that may run code
GATEWAY_AGENT_RUNS=true     # for models in agent runs
GATEWAY_SHELL_SESSIONS=true # this toolkit
```

Restart with `docker compose up -d`. Volunteers need a Go peer node with the sandbox (`setup.sh --sandbox ...`) and
runner 0.4.0; nothing else to set.

A client (editor of the project) starts a server and calls it from a second process:

```bash
T="Authorization: Bearer $KEY"; P="$GW/v1/projects/$PID/workspace/tools"
curl -sS -H "$T" -d '{"arguments":{"argv":["python3","-u","-m","http.server","8000"]}}' "$P/process_start"
curl -sS -H "$T" -d '{"arguments":{"proc_id":"p1","wait_ms":3000}}' "$P/process_read"
curl -sS -H "$T" -d '{"arguments":{"argv":["python3","-c","import urllib.request as u;print(u.urlopen(\"http://127.0.0.1:8000/\").status)"]}}' "$P/process_start"
curl -sS -H "$T" -d '{"arguments":{"proc_id":"p2","wait_ms":5000}}' "$P/process_read"
curl -sS -H "$T" -d '{}' "$P/session_close"
```

A REPL: `process_start` with `["python3","-u","-i"]`, then `process_write` `{"proc_id":"p1","data":"1+1\n"}` and
`process_read` with `wait_ms`. In an agent run the model calls the same tools; the owner approves each start and write.

## 5. Dependencies

None added: Go standard library only. CVE check 2026-11-12: `govulncheck` on P2P-AI-Gateways/Go with Go 1.27.4
(section 8).

## 6. Limitations and known risks

- **Experimental**, off by default. Go gateway only; the Python, TypeScript and Rust gateways do not offer it.
- **Go node and Linux runner only** (runner 0.4.0, `sessions_v1`); a Windows runner is a later step.
- **A session holds the runner**: no other sandbox tool runs on that node until it ends. Close sessions when done;
  the idle limit (300 s) bounds a forgotten one.
- **Idle means no calls.** A server that nobody reads for 300 s is closed with its session; read with `wait_ms` to keep
  it while waiting.
- **Latency.** Every call travels with the node's heartbeat, so one takes a few seconds; `wait_ms` lets one read cover
  that gap.
- **No terminal, no Ctrl-C** (pipes, not a TTY): start REPLs unbuffered (`python3 -u -i`); `process_stop` ends a
  program.
- **Copy changes are not seen**: the session works on the snapshot taken at `session_open`; to test new edits, close
  and start again.
- **Binary output** arrives as U+FFFD in `data`; offsets stay exact byte counts.

## 7. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| The tools are not listed | `GATEWAY_SHELL_SESSIONS` off, or the copy's node has no `sessions_v1` | set it to `true`; use a Go node with runner 0.4.0 |
| `503 service_unavailable` "this toolkit is not enabled" | `GATEWAY_SHELL_SESSIONS=false` | set it to `true` and restart the gateway |
| `403 exec_not_allowed` | `GATEWAY_EXEC` does not cover the key | add the key, or use `admin` with an admin key |
| `409 no_session` | `process_read`/`write`/`stop`/`list` before a `process_start` | start a program first |
| `409 session_ended` | idle limit, wall clock, run ended, or the node or copy changed | start again (a new session) |
| `409 tool_in_progress` | another call of the same session is still waiting | wait for it; use shorter `wait_ms` |
| `503` naming `session_close` on `run_command`/`run_tests` | a session holds the node's runner | call `session_close` |
| `429 too_many_sessions` | the key has 2 sessions open (other projects or runs) | close one with `session_close` |
| `503 busy` "too many process sessions" | the gateway has 32 sessions open | retry later |
| `429 resource_exhausted` from the runner | 3 processes running or 16 started | stop one, or close and start again |
| A REPL prints nothing | it buffers without a TTY | start it unbuffered (`python3 -u -i`) |

## 8. Test evidence

- Whole Go gateway module (`go vet`, `GOOS=windows go vet`, `go test ./... -race`, incl. `TestShellSession*` with
  hostile arguments, a lying node, the off switch, timers and limits), cloud, commit `a43135a`:
  [2026-11-12_022738Z_shell-session_a43135a](../../HistoryTest/runs/2026-11-12_022738Z_shell-session_a43135a/RUN.md) (pass).
- The same suite again after merging main with #349, commit `2125240`:
  [2026-11-12_023112Z_shell-session_2125240](../../HistoryTest/runs/2026-11-12_023112Z_shell-session_2125240/RUN.md) (pass).
- `govulncheck` (Go 1.27.4), no vulnerabilities found:
  [2026-11-12_022906Z_shell-session_a43135a](../../HistoryTest/runs/2026-11-12_022906Z_shell-session_a43135a/RUN.md).
- Real gateway, Go node and runner container, `scripts/shell_session_stack_e2e.py`, 16 of 16 checks:
  [2026-11-12_022908Z_shell-session_a43135a](../../HistoryTest/runs/2026-11-12_022908Z_shell-session_a43135a/RUN.md) (pass).
- PC (Windows gateway tests, the stack check under WSL) and an agent run with a real model: pending.
