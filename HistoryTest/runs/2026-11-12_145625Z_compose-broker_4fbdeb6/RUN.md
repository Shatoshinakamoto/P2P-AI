# 2026-11-12_145625Z_compose-broker_4fbdeb6 — Volunteer stack with the docker-tests overlay (repeat, vendored build)

- **Date (UTC) / duration:** 2026-11-12T14:56:25Z / 93.0 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 4fbdeb6aaf0e75c00d2ccc59a907b86542297f34 (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** compose-broker (integration test)
- **Machine:** cloud container

## What was tested and why

deploy/volunteer with its own gateway, the mock Ollama and compose.docker-tests.yml: every service healthy; the broker has network none, a read-only root, no capabilities, UID 10007:10001 and the socket group read by p2pcompose --socket-gid; the node has P2P_NODE_COMPOSE_SOCKET; the node UID can open the broker socket and another UID cannot; the static and the running hardening checks pass. Repeat of the run before it, which stopped at the image build.

## How it was run

A scratch script (steps in NOTES.md): images built from git archive HEAD with the gateway modules vendored on the host, setup.sh --mock-ollama --no-build --no-start, overlay added to .env, docker compose up --wait, checks, compose-hardening-check.py static and --running with --helper-image, down -v.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 11, failed 1, skipped 0 (packages); exit code 1; duration 93.0 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `4fbdeb6aaf0e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_145625Z_compose-broker_4fbdeb6`
