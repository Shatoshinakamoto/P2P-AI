# 2026-12-01_144515Z_gateway_9916eb1 — Go gateway full suite after TestWorkspaceSyncNodeRestart fix

- **Date (UTC) / duration:** 2026-12-01T14:45:15Z / 145.8 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 9916eb10c8901a83a270e394d44d896cb0cf8b18 / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

go vet + go test ./...; the restart test's old fake node no longer trips the auth lockout (29 -> 2 failed auths)

## How it was run

go vet ./... && go test ./... -count=1

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 2 (packages); exit code 0; duration 145.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9916eb10c890` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_144515Z_gateway_9916eb1`
