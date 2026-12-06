# 2026-12-06_124921Z_gateway_f082615 — Gateway flow + gateway packages with linux-native / windows-mxc backends

- **Date (UTC) / duration:** 2026-12-06T12:49:21Z / 124.8 s
- **Requested by / task or thread:** native sandbox build thread (NB1-NB4)
- **Commit / branch / PR:** f0826153835d883efec9107ba2e87bdda2e102e4 / claude/project-thread-tzb64y
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Flow schema and gateway package tests after adding the linux-native and windows-mxc backends and the copy backend record.

## How it was run

go test -count=1 ./internal/flow/ ./internal/gateway/

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 0, skipped 0 (packages); exit code 0; duration 124.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go test -count=1 ./internal/flow/ ./internal/gateway/

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_124921Z_gateway_f082615`
