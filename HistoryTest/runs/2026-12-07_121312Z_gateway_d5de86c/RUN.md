# 2026-12-07_121312Z_gateway_d5de86c — M6 option B: head-only swarm runs (re-run)

- **Date (UTC) / duration:** 2026-12-07T12:13:12Z / 150.9 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** d5de86ce450d3d357dff1749bb228facfa049e8b / claude/project-thread-b9erpn
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Go gateway gofmt, vet, all packages after the config schema entry

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 150.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d5de86ce450d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_121312Z_gateway_d5de86c`
