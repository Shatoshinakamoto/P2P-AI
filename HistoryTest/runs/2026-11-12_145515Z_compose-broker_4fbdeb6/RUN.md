# 2026-11-12_145515Z_compose-broker_4fbdeb6 — Compose broker image as a hardened container

- **Date (UTC) / duration:** 2026-11-12T14:55:15Z / 3.6 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 4fbdeb6aaf0e75c00d2ccc59a907b86542297f34 (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** compose-broker (integration test)
- **Machine:** cloud container

## What was tested and why

The broker image built from this commit, run with no network, a read-only root, no capabilities and UID 10007 in the socket's group: it reports network none; a gateway-signed test through its socket passes; a test signed by another key is refused; no test object is left.

## How it was run

docker build -f deploy/Dockerfile.compose-broker -t p2p-ai/compose-broker:dev . then P2P_COMPOSE_IT_IMAGE=p2p-ai/compose-broker:dev P2P_COMPOSE_IT_DOCKER=/var/run/docker.sock go test -count=1 -v -run TestBrokerContainer ./internal/composebroker/

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (tests); exit code 0; duration 3.6 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_145515Z_compose-broker_4fbdeb6`
