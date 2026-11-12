# `scripts/shell_session_stack_e2e.py`

Real-stack check of the `shell-session` toolkit ([../features/shell-session-tools.md](../features/shell-session-tools.md)):
the Go gateway, the Go node and the sandbox runner together. Added 2026-11-12.

## Synopsis

```
python3 scripts/shell_session_stack_e2e.py [--image REF] [--no-build] [--keep]
```

Linux only (the node shares a Unix socket with the runner container). Needs Go (the version in the two `go.mod`
files or newer), Docker, Node.js 22.13+ (the node's workspace tool host) and Python 3.10+. Runs as a normal user that
may use Docker, or as root (then the runner still runs as its own user 10002:10001); no `sudo`.

## Options

| Option | Argument | Default | What it does |
|---|---|---|---|
| `--image` | image reference | `p2p-ai/sandbox:dev` | The runner image |
| `--no-build` | none | off (build) | Use the image as it is instead of building `deploy/Dockerfile.sandbox` first |
| `--keep` | none | off | Keep the work folder (logs, configs, the run's throw-away keys) and the runner container `p2p-shell-session-e2e-<pid>`; remove them with `rm -rf` and `docker rm -f` |
| `-h`, `--help` | none | | Print the help |

No environment variable is read. Security of `--keep`: the work folder (0700) then keeps the run's throw-away admin
key, enrollment token and node key until you delete it; they are valid only for the loopback gateway of that run.

## What it does

1. Builds the gateway and the node from this checkout into a private `mktemp` folder, and the runner image (unless
   `--no-build`).
2. Generates the run's admin key, enrollment token and signing key with a CSPRNG (never printed).
3. Starts the test-only mock Ollama and the gateway on 127.0.0.1 with `GATEWAY_WORKSPACE_SYNC`,
   `GATEWAY_WORKSPACE_TOOLS`, `GATEWAY_EXEC=all` (throw-away gateway only) and `GATEWAY_SHELL_SESSIONS=true`.
4. Starts the runner like `deploy/peer-node/compose.yml` does: `--network none`, `--read-only`, `--cap-drop ALL`,
   `no-new-privileges`, non-root, PID 1, process, memory and CPU limits, tmpfs `/work` and `/tmp`; it mounts only the
   socket folder and the gateway's public key (read-only).
5. Starts the Go node with the runner's socket and the workspace tool host, creates a key and a project with one file,
   and has the project copied to the node.
6. Calls the tools as a client does and prints `PASS`/`FAIL` lines, the runner's log and `N/M checks passed`; then
   stops every process and removes the container and the folder (unless `--keep`).

Checks:

| # | Check |
|---|---|
| 1-3 | setup: a key, a committed project, its copy on the node |
| 4 | the six tools are listed and available |
| 5 | hostile arguments are refused before anything is sent (NUL in argv, empty argv, `cwd` outside, a bad process id, data over 4096 bytes) |
| 6-8 | a Python web server starts, its output is read, and a second process gets the project's file from it over loopback |
| 9 | a session process cannot reach the internet (`1.1.1.1:80`) |
| 10 | a REPL (`python3 -u -i`) answers through `process_write` |
| 11 | `run_command` is refused while the session holds the runner, naming `session_close` |
| 12-15 | `process_stop`, `process_list`, `session_close`, and no session afterwards |
| 16 | after the close the runner runs a `run_command` again |

## Security

- Keys are throw-away and stay in the 0700 work folder; the gateway listens only on loopback. Nothing is published.
- `GATEWAY_EXEC=all` is set only for this throw-away gateway; never use it this way on a shared gateway.
- No flag weakens the runner; it runs with the production hardening.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | every check passed |
| 1 | a check failed |
| 2 | setup error: wrong platform, a tool missing, a build failed, or a part did not start |

## Examples

```bash
# Build the runner image and check the whole stack
python3 scripts/shell_session_stack_e2e.py

# Use an image that is already built, keep logs for inspection
python3 scripts/shell_session_stack_e2e.py --no-build --keep

# Record the run in HistoryTest (CLAUDE.md section 9)
python3 scripts/history_test.py run --area shell-session --kind e2e --machine cloud \
  --title "shell-session tools on a real gateway, node and runner" --what "..." --how "..." \
  --by "<thread>" --branch-or-pr "<branch>" --cwd . --timeout 900 -- python3 scripts/shell_session_stack_e2e.py
```

## Test evidence

See [../features/shell-session-tools.md](../features/shell-session-tools.md) section 8.
