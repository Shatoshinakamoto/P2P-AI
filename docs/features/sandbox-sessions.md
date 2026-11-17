# Process sessions in the sandbox runner (`shell-session`, runner half)

Added 2026-11-12. Runner `p2psandbox` 0.4.0 (feature `sessions_v1`) and the Go node (node feature `sessions_v1`).
Step 4 of [node-net-compose-desktop-design.md](node-net-compose-desktop-design.md). The Go gateway tools that use it
(`process_start`, `process_read`, `process_write`, `process_stop`, `process_list`, `session_close` in the experimental
`shell-session` toolkit, off unless `GATEWAY_SHELL_SESSIONS`) were added the same day:
[shell-session-tools.md](shell-session-tools.md).

## 1. Overview

A `run_job` runs steps that each go to the end. A model that develops and tests software also needs processes that
keep running while it does something else: start a web server and then call it from a second process, drive a REPL or
a debugger through its input, watch a build in watch mode. Desktop Commander gives a model this on the user's own
computer, which on a volunteer's machine would be a back door. Process sessions give the same capability **inside the
sandbox runner**: no network, no host files, nothing left behind.

## 2. How it works

```mermaid
sequenceDiagram
  participant G as Gateway
  participant N as Node (Go)
  participant R as Sandbox runner (PID 1, no network)
  G->>N: signed session_open {session_id, wall_s, idle_s, files, inputs, workspace}
  N->>R: POST /v1/sandbox/session/open {envelope unchanged, input_data, workspace_files}
  R-->>N: {session} (the runner is now held by this session)
  G->>N: signed session_op {op: start, argv}
  N->>R: POST /v1/sandbox/session/op {envelope unchanged}
  R-->>N: {proc: p1 running}
  G->>N: signed session_op {op: read, proc_id: p1, offset, wait_ms}
  R-->>N: {data, next_offset, dropped_bytes, eof}
  G->>N: signed session_op {op: close}
  R-->>N: {closed, procs} (every process killed, workspace deleted)
```

- **Open.** `session_open` carries the same `files`, `inputs` (by reference, `input_grant`), `env` and `workspace`
  (a snapshot of the node's project copy) fields as a `run_job`, plus `session_id` (`[A-Za-z0-9_-]{1,64}`), `wall_s`
  (1 to `P2P_SANDBOX_MAX_SESSION_S`, default 600 or the maximum if lower) and `idle_s` (10-600, default 300). It may
  not carry `steps` or `collect`. The runner creates a fresh 0700 workspace, writes the files, and the session holds
  the runner: a `run_job` or a second session gets `429 resource_exhausted` until it closes.
- **Operations.** Every `session_op` is its own signed envelope naming the session:

  | `op` | Fields | Result |
  |---|---|---|
  | `start` | `argv` (1-64 strings, no NUL), `cwd?` (workspace-relative), `timeout_s?` (1 to the time left) | `{proc}`: `proc_id` `p1`, `p2`, ... |
  | `read` | `proc_id`, `offset?` (byte, default 0), `max_bytes?` (1-65536, default 16384), `wait_ms?` (0-5000) | `{proc, data, offset, next_offset, dropped_bytes, eof}` |
  | `write` | `proc_id`, `data?` (string, at most 4096 bytes), `close_stdin?` | `{written, stdin_full, stdin_open}` |
  | `stop` | `proc_id` | `{proc}` after SIGTERM, or SIGKILL 2 s later |
  | `list` | none | `{session, procs}` |
  | `close` | none | `{closed: true, procs}` |

  `proc` is `{proc_id, argv, cwd, state: running|exited|stopped|timed_out, exit_code, signal?, started_at,
  duration_ms, output_bytes, stdin_open}`. stdout and stderr are merged into one ring of the newest 256 KiB per
  process; `output_bytes` counts everything, and a read from an offset the ring no longer holds starts at the oldest
  byte kept and reports `dropped_bytes`. A read never ends inside a UTF-8 sequence. `read` with `wait_ms` returns as
  soon as new output arrives, the process ends or the time passes.
- **Close.** A session ends on `close`, after `idle_s` without any operation, at `wall_s`, or when a `cancel_run`
  names its id (the gateway ended the run). Every process group is killed, and because the runner is PID 1 of its
  container every other process too (also one that called `setsid`); then the workspace is deleted, the runner is free
  and the integrity check (`AfterJob`: the socket is still the runner's) runs. A later operation gets `404 not_found`
  with `the session ended (closed|idle|wall|cancelled)` for the last 16 sessions.
- **Node.** The Go node forwards both commands unchanged (`P2P-AI-Nodes/Go/internal/node/sandbox_session.go`), adds
  `input_data` and `workspace_files` to a `session_open` exactly as for a `run_job`, and relays the runner's answer as
  the command result. Commands reach the node with its heartbeat (every 5 s by default), so each operation takes a few
  seconds end to end; `wait_ms` lets one read cover that gap.
- **Limits.** 3 processes running at once and 16 started per session; 256 KiB of output kept per process; reads up to
  64 KiB; writes up to 4096 bytes with a 2 s deadline (a process that does not read its input gets `stdin_full: true`
  instead of holding the runner); waits up to 5 s. The open answer lists them under `session.limits`; info lists
  `max_session_s` under `limits`.

Files: `P2P-AI-Nodes/Go/internal/sandbox/session.go` (sessions), `server.go` (routes), `spec.go` (`ParseSession`,
shared `parseStep`), `runner.go` (`resolveCommand`, `Cancel`), `cmd/p2psandbox/main.go`
(`P2P_SANDBOX_MAX_SESSION_S`); `internal/node/sandbox_session.go` (forwarding).

## 3. How it is secure

| Threat | Control | Standard |
|---|---|---|
| A node, a job or a session process makes up an operation | every `session_open` and `session_op` is a gateway-signed envelope verified by the runner itself (gateway id, Ed25519 signature, expiry, replay cache) and names the session; the node passes it unchanged | CWE-345, CWE-294, NIST SC-8(1) |
| One run reaches another run's processes or files | one session or job at a time; a session never runs beside a job; its workspace is fresh, 0700, and deleted at close | NIST SC-4, AC-4, CWE-377, CWE-459 |
| A process outlives its session | process groups killed at stop and close; kill of every process in the PID namespace at close (runner is PID 1); idle and wall timers; `cancel_run` closes it | CWE-404 |
| Shell injection through argv | argv is an array for execve, validated like a job step (count, size, no NUL); no shell; `cwd` workspace-relative and refused when it is a symlink | CWE-78, CWE-158, CWE-22, CWE-59 |
| A process or a model exhausts the runner | 3 running and 16 started per session; output ring 256 KiB per process (old output dropped, never blocks the child); bounded reads, writes and waits; write deadline; `timeout_s` per process; request bodies bounded before parsing | CWE-400, CWE-770 |
| The session reaches the network or the volunteer's LAN | the runner container has no network interface but loopback (it refuses to start otherwise); a server in the session is reachable only by processes of the same session | NIST SC-7 |
| Runner secrets or environment leak into processes | the session's environment is built from scratch like a job's (PATH, HOME, TMPDIR fixed; no `LD_*`) | CWE-526, CWE-427 |
| Error texts leak input | fixed messages that never echo argv or data; the node passes only known codes and texts up to 200 bytes | CWE-209, CWE-117 |
| A volunteer cannot end work | `close` and `stop` are accepted in every node mode (also `DISABLED`); the operator can turn sessions off (`P2P_SANDBOX_MAX_SESSION_S=0`) | NIST CM-7, AC-6 |

Output and argv are returned to the gateway as data; the gateway tools rebuild them from allow-listed fields and mark
them untrusted for the model ([shell-session-tools.md](shell-session-tools.md)). Formal compliance needs an assessment; these are the controls applied.

## 4. How to use it

Volunteers: nothing to do. A peer node started with the sandbox (`setup.sh --sandbox ...`) and runner 0.4.0 offers
sessions with the defaults. To change or turn them off, set in `deploy/peer-node/.env`:

```bash
# Longest session in seconds (0-3600); 0 turns sessions off.
P2P_SANDBOX_MAX_SESSION_S=900
```

and restart with `docker compose up -d`. Operators of a Go gateway turn the tools on with `GATEWAY_SHELL_SESSIONS=true`
([shell-session-tools.md](shell-session-tools.md) section 4).

Check a runner image end to end (Docker, Go and openssl; no root):

```bash
scripts/sandbox-session-e2e.sh              # builds deploy/Dockerfile.sandbox, then runs the checks
scripts/sandbox-session-e2e.sh --no-build --image p2p-ai/sandbox:dev-core-ubuntu2604
```

See [../commands/sandbox-session-e2e.md](../commands/sandbox-session-e2e.md).

## 5. Dependencies

None added: Go standard library only (`os/exec`, `os.Pipe` with write deadlines, `sync`, `unicode/utf8`). The e2e
script uses Docker, Go and openssl already required by the project. CVE check 2026-11-12: `govulncheck` on
P2P-AI-Nodes/Go with Go 1.27.4 (see test evidence).

## 6. Limitations and known risks

- **Go gateway only.** Only the Go gateway's `shell-session` toolkit sends `session_open`, and only with
  `GATEWAY_SHELL_SESSIONS=true`.
- **A session holds the runner.** While a session is open no `run_job` runs on that peer (it gets `429`); the idle
  limit (default 300 s) and `P2P_SANDBOX_MAX_SESSION_S` bound that. Gateways should prefer another peer for jobs.
- **No terminal.** Processes get a pipe, not a TTY: programs that need one (full-screen editors, `top`) do not work;
  `python3 -i` and most REPLs and debuggers work with `-u` or line buffering. Ctrl-C cannot be sent; `stop` ends the
  process.
- **Idle means no operations.** A running server with no `session_op` for `idle_s` is closed with its session.
- **Output is lossy for binary data.** `data` is a JSON string; bytes that are not UTF-8 arrive as U+FFFD, while
  offsets stay exact byte counts.
- **Zombies of escaped processes** (re-parented to the runner) are reaped only when the session closes; they count
  against `P2P_SANDBOX_MAX_PROCS` until then.
- **Go and Python nodes.** The Python node forwards sessions since 2026-11-17 (`p2pnode/sandbox.py`, the same
  rules as the Go node). The TypeScript, Rust and C++ nodes do not (they do not list `sessions_v1`).
- **Linux runner only**, like every sandbox job; a Windows runner is a later step.

## 7. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| `429 resource_exhausted` "sandbox busy" on `session_open` or `run_job` | a session or a job is running | wait for it to close (idle limit) or close it; jobs prefer another peer |
| `404 not_found` "the session ended (idle)" | no operation for `idle_s` | open a new session; read with `wait_ms` to keep it busy while waiting |
| `400 invalid_argument` "sessions are off on this runner" | `P2P_SANDBOX_MAX_SESSION_S=0` | set it above 0 and restart the runner |
| `400 failed_precondition` "command not found" | argv[0] is not on the runner's PATH | use a program of the image, or `./script` from the workspace |
| `write` returns `stdin_full: true` | the process is not reading its input | read its output, then write again |
| A REPL prints nothing | it buffers output without a TTY | start it unbuffered (`python3 -u -i`) |

## 8. Test evidence

- Unit tests of the whole Go node module (runner and node, race detector), `go vet` and `GOOS=windows go vet`, cloud,
  commit `69e2112`: [2026-11-12_020243Z_sandbox-sessions_69e2112](../../HistoryTest/runs/2026-11-12_020243Z_sandbox-sessions_69e2112/RUN.md) (pass).
- `govulncheck` (Go 1.27.4), no vulnerabilities found: [2026-11-12_020329Z_sandbox-sessions_69e2112](../../HistoryTest/runs/2026-11-12_020329Z_sandbox-sessions_69e2112/RUN.md).
- Real runner container (PID 1, no network, read-only, non-root), `scripts/sandbox-session-e2e.sh`, 6 of 6 checks:
  [2026-11-12_020331Z_sandbox-sessions_69e2112](../../HistoryTest/runs/2026-11-12_020331Z_sandbox-sessions_69e2112/RUN.md).
- After the Git Bash changes, Linux unchanged, 6 of 6, commit `a442c7a`: [2026-11-12_073223Z_sandbox-sessions_a442c7a](../../HistoryTest/runs/2026-11-12_073223Z_sandbox-sessions_a442c7a/RUN.md) (pass; the run before it, `2026-11-12_073145Z_sandbox-sessions_a442c7a`, is invalid: the cloud Docker daemon was not running).
- PC (Windows Docker Desktop, Git Bash): pending. Round rd8 could not start it (`bash` was the WSL launcher). Gateway tools: [shell-session-tools.md](shell-session-tools.md) section 8.
