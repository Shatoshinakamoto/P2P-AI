# 2026-12-07_112135Z_gateway-schedules_63bde32 — govulncheck of the Go gateway module with schedules + ratings

- **Date (UTC) / duration:** 2026-12-07T11:21:35Z / 2.5 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 63bde32cb329b10b294539d09bcde2c1d85579a3 (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway-schedules (scan test)
- **Machine:** cloud container

## What was tested and why

govulncheck ./... (Go standard library and module dependencies)

## How it was run

~/go/bin/govulncheck ./...

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 2.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `63bde32cb329` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_112135Z_gateway-schedules_63bde32`
