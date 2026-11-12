# 2026-11-12_150811Z_compose-broker_0d0e342 — Broker engine tests with extra probe addresses (all engine tests)

- **Date (UTC) / duration:** 2026-11-12T15:08:11Z / 14.8 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 0d0e3424be784fc668dc1e36be022d63561d52fe / claude/project-thread-zbymsc
- **Area / components under test:** compose-broker (integration test)
- **Machine:** cloud container

## What was tested and why

Every TestEngine test on the cloud's Docker 29.9.2 with P2P_COMPOSE_IT_PROBE_URLS (cloud metadata address, an RFC 5737 documentation address), plus the broker unit tests: isolation with the extra probes, outcomes, disk budget, pull by tag, sweep.

## How it was run

go test -count=1 ./internal/composebroker/ (unit) then P2P_COMPOSE_IT_DOCKER=/var/run/docker.sock P2P_COMPOSE_IT_PROBE_URLS=http://169.254.169.254/,http://192.0.2.1:80/ go test -count=1 -v -run TestEngine ./internal/composebroker/

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 0 (tests); exit code 0; duration 14.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `0d0e3424be78` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_150811Z_compose-broker_0d0e342`
