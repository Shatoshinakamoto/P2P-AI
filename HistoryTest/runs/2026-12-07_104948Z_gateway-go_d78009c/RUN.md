# 2026-12-07_104948Z_gateway-go_d78009c — Gateway suite after restoring #676 losses + council test fix

- **Date (UTC) / duration:** 2026-12-07T10:49:48Z / 145.1 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** d78009c7 / not recorded
- **Area / components under test:** gateway-go (unit test)
- **Machine:** cloud container

## What was tested and why

Full gateway package (vet + tests) with CWF-17 and settings-share disk copy restored; council test fixed; council test also 40x

## How it was run

go vet + go test -count=1 ./internal/gateway/ ; go test -count=40 -run TestNexusCouncilRoute

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

See log

passed 2, failed 0, skipped 0 (packages); exit code 0; duration 145.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d78009c7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_104948Z_gateway-go_d78009c`
