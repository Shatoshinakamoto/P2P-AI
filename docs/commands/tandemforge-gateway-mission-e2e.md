# `scripts/tandemforge_gateway_mission_e2e.py`

Real-stack check of TandemForge missions on a gateway (ADR-028 client side, phase C4c,
[../features/tandemforge-interop.md](../features/tandemforge-interop.md)). TandemForge's mission client
(`tandemforge/p2pai_missions.py`) runs against this checkout's Go gateway, Go node and sandbox runner, with a scripted
test-only model. Added 2026-11-17.

## Synopsis

```
python3 scripts/tandemforge_gateway_mission_e2e.py --tandemforge PATH [--python PY] [--image REF] [--no-build] [--keep]
```

Linux only (the node shares a Unix socket with the runner container). Needs Go, Docker, Node.js 22.13+ (the node's
workspace tool host), git, Python 3.10+, and a TandemForge checkout whose Python dependencies (`httpx`, `fastapi`)
are installed in `--python`. Runs as a normal user that may use Docker, or as root; no `sudo`.

## Options

| Option | Argument | Default | What it does |
|---|---|---|---|
| `--tandemforge` | folder | required | A TandemForge checkout with `packages/python/src/tandemforge/p2pai_missions.py` |
| `--python` | interpreter | this Python | The Python that runs the TandemForge side (needs its dependencies) |
| `--image` | image reference | `p2p-ai/sandbox:dev` | The runner image |
| `--no-build` | none | off (build) | Use the image as it is instead of building `deploy/Dockerfile.sandbox` first |
| `--keep` | none | off | Keep the work folder and the runner container `p2p-tf-mission-e2e-<pid>` |
| `-h`, `--help` | none | | Print the help |

The script also starts itself with `--mock-ollama PORT` (the scripted model) and `--client WORK URL KEY` (the
TandemForge side); those are internal. No environment variable is read; the TandemForge side gets
`PYTHONPATH` and `TANDEMFORGE_P2PAI_CONNECTIONS_DIR` (inside the work folder) from the script. Security of `--keep`:
the work folder (0700) keeps the run's throw-away admin key, enrollment token, node key and gateway key until you
delete it; they are valid only for the loopback gateway of that run.

## What it does

1. Builds the gateway and the node into a private `mkdtemp` folder, and the runner image (unless `--no-build`).
2. Starts the scripted model, the gateway (`GATEWAY_WORKSPACE_SYNC`, `GATEWAY_WORKSPACE_TOOLS`, `GATEWAY_EXEC=all`
   for this throw-away gateway only, `GATEWAY_AGENT_RUNS`), the runner with the production hardening (`--network
   none`, `--read-only`, `--cap-drop ALL`, `no-new-privileges`, non-root, limits) and the node, all on 127.0.0.1.
3. Creates a throw-away key and waits until the node serves the model.
4. The TandemForge side makes a git project (a bug in `src/app.py`, a unittest test, a `.env` with a random value),
   adds a connection (trust mine) with the key and consent, and checks:
   - a mission with the project set to "this computer only" is refused;
   - a mission with "my gateways": events in order, only the 3 tracked files without secrets sent, the run asked for
     the offered file tools and `run_tests` (never `run_command`), TandemForge approved the write and `run_tests`,
     the tests passed in the node's sandbox, the change set holds the fix, the project on disk is unchanged, and the
     caps counted the mission;
   - a follow-up mission reuses the gateway project, and clean-up a day later deletes it.
5. The script checks that the `.env` value is in no file the gateway stored, prints `SUMMARY: N passed, M failed`,
   stops everything and removes the folder and the container (unless `--keep`).

The scripted model reads `src/app.py`, writes the fix, runs `run_tests` with `unittest`, then answers. It proves the
wiring, not model quality.

## Exit codes and output

`0` every check passed, `1` a check failed, `2` setup error (build, a part did not start). Output: `PASS:`/`FAIL:`
lines with short details, then the summary line.

## Examples

```
# Basic: build everything and run.
python3 scripts/tandemforge_gateway_mission_e2e.py --tandemforge ../TandemForge --python ../TandemForge/.venv/bin/python

# Reuse a runner image you already built.
python3 scripts/tandemforge_gateway_mission_e2e.py --tandemforge ../TandemForge --no-build

# Keep the logs to debug a failure (delete the folder and the container afterwards).
python3 scripts/tandemforge_gateway_mission_e2e.py --tandemforge ../TandemForge --no-build --keep
```

If Docker Hub answers 429 while building the runner image, start Docker with a registry mirror
(`dockerd --registry-mirror https://mirror.gcr.io`) or pull the base images first.

## Security

Every listener is on loopback with an ephemeral port; keys are per run (CSPRNG), never printed; children get an
environment built from scratch (CWE-526) and argument lists, never a shell (CWE-78); the runner has no network. The
scripted model is test-only.
