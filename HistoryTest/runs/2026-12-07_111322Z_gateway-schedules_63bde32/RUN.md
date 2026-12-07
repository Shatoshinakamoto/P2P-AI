# 2026-12-07_111322Z_gateway-schedules_63bde32 — Go gateway full test suite with scheduled prompts + ratings (ADR-059 SF1/SF2)

- **Date (UTC) / duration:** 2026-12-07T11:13:22Z / 156.7 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 63bde32cb329b10b294539d09bcde2c1d85579a3 (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway-schedules (unit test)
- **Machine:** cloud container

## What was tested and why

All Go gateway packages after adding schedules.go, schedule_rules.go, schedules_api.go, feedback.go

## How it was run

go vet + go test ./... in P2P-AI-Gateways/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 0 (packages); exit code 0; duration 156.7 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_111322Z_gateway-schedules_63bde32`
