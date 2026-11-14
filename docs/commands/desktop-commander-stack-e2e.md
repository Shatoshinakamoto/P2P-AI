# `scripts/desktop_commander_stack_e2e.py`

Real-stack check of the opt-in Desktop Commander tools ([../features/desktop-commander-upstream.md](../features/desktop-commander-upstream.md)):
one Go gateway, one Go node and one hardened runner of the `desktop-commander-debian12` image. Added 2026-11-14.

## Synopsis

```
python3 -I scripts/desktop_commander_stack_e2e.py [--image REF] [--keep]
```

Linux only (the node shares a Unix socket with its runner container). Needs Go (the version in the two `go.mod` files
or newer), Docker, Node.js 22.13+ (the node's workspace tool host) and Python 3.10+. The runner image must be on the
host already; the script builds only the gateway and the node binaries. Runs as a normal user that may use Docker, or
as root (the runner still runs as its own user 10002:10001); no `sudo`.

## Options

| Option | Argument | Default | What it does |
|---|---|---|---|
| `--image` | image reference (lower-case, optional tag and `@sha256:` digest) | `p2p-ai/sandbox:desktop-commander-debian12` | The runner image. It must have `/usr/local/bin/p2psandbox`, `/usr/local/bin/desktop-commander` and the probe |
| `--keep` | none | off | Keep the work folder (logs, configs, the run's throw-away keys) and the runner container `p2p-dc-e2e-<pid>-0`; remove them with `rm -rf` and `docker rm -f` |
| `-h`, `--help` | none | | Print the help |

No environment variable is read. Security of `--keep`: the work folder (0700) keeps the run's throw-away admin key,
enrollment token and node key until you delete it; they are valid only for the loopback gateway of that run.

## What it does

1. Builds the gateway and the node from this checkout into a private `mktemp` folder; generates the run's keys with a
   CSPRNG (never printed).
2. Starts the test-only mock Ollama and the gateway on 127.0.0.1 with `GATEWAY_WORKSPACE_SYNC`, `GATEWAY_WORKSPACE_TOOLS`
   and `GATEWAY_EXEC=all` (throw-away gateway only).
3. Starts the runner like `deploy/peer-node/compose.yml` does (`--network none`, `--read-only`, `--cap-drop ALL`,
   `no-new-privileges`, non-root, PID 1, limits, tmpfs `/work` and `/tmp`) and the node.
4. Commits a project with `src/calc.py`, `README.md` and a one-page PDF made by the script, copies it to the node and
   calls the tools as a client does. Prints `PASS`/`FAIL` lines, the runner's last log lines and `N/M checks passed`.

| # | Check |
|---|---|
| 1-4 | setup: the node and runner attach, a key (rps 20), a committed project, its copy answers a first call |
| 5 | the four `dc_*` tools are listed for the project |
| 6-11 | `dc_read_file` on a source file and on the PDF, `dc_list_directory`, `dc_get_file_info` (line count), `dc_search` by content and by name |
| 12 | answers show workspace paths, not the runner's folders or the server's HOME |
| 13-17 | refused: a path outside the workspace, the server's URL mode, an upstream-only argument, the server's write and process tools |

A runner without the server getting no job is covered by the gateway unit test `TestDesktopCommanderToolsNeedTheOptInRunner`.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | every check passed |
| 1 | a check failed |
| 2 | setup error: wrong platform, a tool or the image missing, a build failed, or a part did not start |

## Examples

```bash
# The opt-in image, built first:
SANDBOX_TOOLKIT=desktop-commander-debian12 docker compose -f deploy/compose.yml --profile sandbox build sandbox
python3 -I scripts/desktop_commander_stack_e2e.py

# Another tag, logs kept
python3 -I scripts/desktop_commander_stack_e2e.py --image p2p-ai/sandbox:dc-test --keep

# Record the run in HistoryTest (CLAUDE.md section 9)
python3 scripts/history_test.py run --machine cloud --area desktop-commander --kind e2e --cwd . --timeout 1200 \
    --title "Desktop Commander upstream tools, real stack" -- python3 -I scripts/desktop_commander_stack_e2e.py
```

## Test evidence

- [2026-11-14_124428Z_desktop-commander_a708aea](../../HistoryTest/runs/2026-11-14_124428Z_desktop-commander_a708aea/RUN.md):
  17 of 17, with a TEST ONLY stand-in of the image (the release image cannot be built in the cloud container).
