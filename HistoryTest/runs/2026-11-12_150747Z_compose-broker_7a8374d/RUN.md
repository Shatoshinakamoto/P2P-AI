# 2026-11-12_150747Z_compose-broker_7a8374d — Broker isolation test with extra probe addresses

- **Date (UTC) / duration:** 2026-11-12T15:07:47Z / 3.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 7a8374d574ef46daf31ad16a012b3c980339629d / claude/project-thread-zbymsc
- **Area / components under test:** compose-broker (integration test)
- **Machine:** cloud container

## What was tested and why

TestEngineStackIsolated on the cloud's Docker 29.9.2 with P2P_COMPOSE_IT_PROBE_URLS set to the cloud metadata address and a documentation address (RFC 5737): with the extra probes the test stack still reaches its own web service and nothing else (host addresses, the two extra addresses, 1.1.1.1, example.com, DNS).

## How it was run

P2P_COMPOSE_IT_DOCKER=/var/run/docker.sock P2P_COMPOSE_IT_PROBE_URLS=http://169.254.169.254/,http://192.0.2.1:80/ go test -count=1 -v -run TestEngineStackIsolated ./internal/composebroker/

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (tests); exit code 0; duration 3.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `7a8374d574ef` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_150747Z_compose-broker_7a8374d`
