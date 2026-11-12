# 2026-11-12_145444Z_compose-broker_4fbdeb6 — Compose broker against a real Docker engine

- **Date (UTC) / duration:** 2026-11-12T14:54:44Z / 14.4 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 4fbdeb6aaf0e75c00d2ccc59a907b86542297f34 (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** compose-broker (integration test)
- **Machine:** cloud container

## What was tested and why

The runner on Docker 29 in the cloud: a two-service stack with a healthcheck and a dependency passes an exec check; from inside, the host's addresses, a public address and DNS are unreachable; no capabilities and no-new-privileges in the test containers; tmpfs volumes; exit code, unhealthy, timeout and disk budget outcomes; a pull by tag from quay.io; the start-up sweep; nothing with the test label left.

## How it was run

P2P_COMPOSE_IT_DOCKER=/var/run/docker.sock go test -count=1 -v -run 'TestEngine' ./internal/composebroker/ (Docker Hub images by pinned digest because anonymous pulls are rate limited here).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 0 (tests); exit code 0; duration 14.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `4fbdeb6aaf0e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_145444Z_compose-broker_4fbdeb6`
