# 2026-11-11_091545Z_gateway_c27fda6 — Go gateway unit tests with the experience store (ADR-023 S1)

- **Date (UTC) / duration:** 2026-11-11T09:15:45Z / 97.1 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** c27fda6ccb4c4066aa242900ea7529e7fe8628f7 / claude/project-thread-wray30
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Every package of the Go gateway after adding the experience store (experience.go, experience_api.go), the mission hooks and the config settings GATEWAY_EXPERIENCE and GATEWAY_EXPERIENCE_MAX_RECORDS

## How it was run

go test ./... -race -count=1 in P2P-AI-Gateways/Go, cloud container, Go toolchain from go.mod

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 97.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c27fda6ccb4c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_091545Z_gateway_c27fda6`
