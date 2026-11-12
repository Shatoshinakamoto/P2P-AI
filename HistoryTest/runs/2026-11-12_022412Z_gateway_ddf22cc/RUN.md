# 2026-11-12_022412Z_gateway_ddf22cc — Go gateway: all tests with the race detector after the share_experience switch

- **Date (UTC) / duration:** 2026-11-12T02:24:12Z / 123.5 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** ddf22cc8879650197d4baf55eebb8f5d0f3dc078 / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

go vet and go test ./... -race -count=1 for the Go gateway after S3b (per-project share_experience; new experience_project_test.go).

## How it was run

go vet ./... && go test ./... -race -count=1 in P2P-AI-Gateways/Go, cloud runner.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 123.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ddf22cc88796` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_022412Z_gateway_ddf22cc`
