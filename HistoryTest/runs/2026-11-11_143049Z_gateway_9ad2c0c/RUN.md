# 2026-11-11_143049Z_gateway_9ad2c0c — Go gateway package tests with the /v1/models requirements filter

- **Date (UTC) / duration:** 2026-11-11T14:30:49Z / 76.5 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** 9ad2c0c4c13860d695ea6575bd684e14fa377936 / local/next
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Full go vet and go test of internal/gateway after adding GET /v1/models?requirements=.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 76.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9ad2c0c4c138` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_143049Z_gateway_9ad2c0c`
