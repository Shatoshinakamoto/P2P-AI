# 2026-11-11_140944Z_gateway_200aa36 — Go gateway: full test suite with idle evaluation jobs and the score store (ADR-023 S2c)

- **Date (UTC) / duration:** 2026-11-11T14:09:44Z / 98.7 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 200aa36d5f3d40d6f332852381c5ada2027f047f / claude/project-thread-wray30
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

The whole Go gateway test suite with the race detector, after adding the idle evaluation coordinator and score store (selftrain.go, selftrain_api.go) and the three GATEWAY_SELF_TRAINING settings. New tests: TestSelfTraining* (off by default, the full flow with a correct and a wrong node, the wire body, the interval, strict opt-in and idle types, trust filter, malformed results, answer cap, trust lowered while running, no answer, node gone, pause switch and its persistence, restart and damaged file, config ranges, graders, fresh tasks).

## How it was run

go test ./... -race -count=1 in P2P-AI-Gateways/Go on a cloud Linux container. The package's fake node over loopback, no real model.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 98.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go test ./... -race -count=1

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_140944Z_gateway_200aa36`
