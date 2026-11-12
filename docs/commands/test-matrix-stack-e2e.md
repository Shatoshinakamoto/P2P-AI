# `scripts/test_matrix_stack_e2e.py`

Real-stack check of `test_matrix` ([../features/test-matrix.md](../features/test-matrix.md)): one Go gateway, and one
Go node with its own sandbox runner per Linux image, each image a different distribution. Added 2026-11-12.

## Synopsis

```
python3 -I scripts/test_matrix_stack_e2e.py [--image REF]... [--fail-on ID] [--keep]
```

Linux only (each node shares a Unix socket with its runner container). Needs Go (the version in the two `go.mod`
files or newer), Docker, Node.js 22.13+ (the nodes' workspace tool host) and Python 3.10+. The runner images must be on
the host already; the script builds only the gateway and the node binaries. Runs as a normal user that may use Docker,
or as root (the runners still run as their own user 10002:10001); no `sudo`.

## Options

| Option | Argument | Default | What it does |
|---|---|---|---|
| `--image` | image reference (lower-case, optional tag and `@sha256:` digest) | the three release images `p2p-ai/sandbox:dev-core-debian12`, `p2p-ai/sandbox:dev-core-ubi9`, `p2p-ai/sandbox:dev-core-ubuntu2604` | One runner image; repeat once per distribution, at least two, all different. Each must have `/usr/local/bin/p2psandbox`, `python3` and `pytest` |
| `--fail-on` | an `/etc/os-release` `ID` (lower-case letters and digits), or `none` | `ubuntu` | One test of the project fails only on this distribution, so the check sees one failure next to passes. `none`: every test passes everywhere |
| `--keep` | none | off | Keep the work folder (logs, configs, the run's throw-away keys) and the runner containers `p2p-test-matrix-e2e-<pid>-<n>`; remove them with `rm -rf` and `docker rm -f` |
| `-h`, `--help` | none | | Print the help |

No environment variable is read. Security of `--keep`: the work folder (0700) then keeps the run's throw-away admin
key, enrollment token and node keys until you delete it; they are valid only for the loopback gateway of that run.

## What it does

1. Builds the gateway and the node from this checkout into a private `mktemp` folder.
2. Generates the run's admin key, enrollment token and signing key with a CSPRNG (never printed).
3. Starts the test-only mock Ollama and the gateway on 127.0.0.1 with `GATEWAY_WORKSPACE_SYNC`,
   `GATEWAY_WORKSPACE_TOOLS` and `GATEWAY_EXEC=all` (throw-away gateway only). Probing stays on, its default.
4. For each image, starts a runner like `deploy/peer-node/compose.yml` does (`--network none`, `--read-only`,
   `--cap-drop ALL`, `no-new-privileges`, non-root, PID 1, process, memory and CPU limits, tmpfs `/work` and `/tmp`,
   only the socket folder and the gateway's public key mounted) and a Go node with that runner and the workspace tool
   host.
5. Creates a key and a project with `calc.py`, `test_calc.py` (two tests) and `test_env.py` (one test that fails on
   `--fail-on`), commits it and has it copied to one node.
6. Calls the tools as a client does and prints `PASS`/`FAIL` lines, one line with every environment's result, the
   runners' last log lines and `N/M checks passed`. Then stops every process and removes the containers and the folder
   (unless `--keep`).

Checks:

| # | Check |
|---|---|
| 1-4 | setup: every node + runner pair attaches, a key, a committed project, its copy on a node |
| 5-7 | hostile arguments are refused (an unknown argument, a framework outside the table, a `cwd` outside the workspace) |
| 8 | `test_matrix` tests every environment (it asks again for up to two minutes while runner probes finish) |
| 9-10 | one entry per distribution, named; the copy's entry first, the others on `version 1` |
| 11-13 | per environment: three tests pass, or on `--fail-on` the distribution test fails and the two others pass |
| 14-16 | `is_error` follows the results, the answer is untrusted and `self_reported`, the note asks for per-environment reporting, no peer id in the answer |
| 17-20 | after a `write_file` only the copy's environment is tested, the others are listed with `copy_has_changes`, and the note says how to test the change everywhere |

## Security

- Keys are throw-away and stay in the 0700 work folder; the gateway and nodes listen only on loopback. Nothing is
  published.
- `GATEWAY_EXEC=all` is set only for this throw-away gateway; never use it this way on a shared gateway.
- No flag weakens the runners; they run with the production hardening.
- Image names and `--fail-on` are allow-listed before they reach `docker` or a file (CWE-20, CWE-78).

## Exit codes

| Code | Meaning |
|---|---|
| 0 | every check passed |
| 1 | a check failed |
| 2 | setup error: wrong platform, a tool or image missing, a build failed, or a part did not start |

## Examples

```bash
# The release images (build them first with deploy/Dockerfile.sandbox.dev-core-<os>)
python3 -I scripts/test_matrix_stack_e2e.py

# Two images, every test passing everywhere, logs kept for inspection
python3 -I scripts/test_matrix_stack_e2e.py --image p2p-ai/sandbox:dev-core-debian12 \
    --image p2p-ai/sandbox:dev-core-ubuntu2604 --fail-on none --keep

# Record the run in HistoryTest (CLAUDE.md section 9)
python3 scripts/history_test.py run --machine cloud --area test-matrix --kind e2e --cwd . --timeout 1200 \
    --title "test_matrix real stack" -- python3 -I scripts/test_matrix_stack_e2e.py
```

## Test evidence

- [2026-11-12_221441Z_test-matrix_7242993](../../HistoryTest/runs/2026-11-12_221441Z_test-matrix_7242993/RUN.md):
  20 of 20, with TEST ONLY stand-in runner images on Debian 12, Ubuntu 24.04 and Alpine 3.22 (the release images
  cannot be built in the cloud container).
- [2026-11-12_221425Z_test-matrix_ff0c1eb](../../HistoryTest/runs/2026-11-12_221425Z_test-matrix_ff0c1eb/RUN.md):
  the first run, 16 of 20, two harness faults (an image without pytest; `write_file` called with the wrong argument
  name), both fixed before the run above.
