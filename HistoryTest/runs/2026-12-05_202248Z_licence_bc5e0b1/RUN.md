# 2026-12-05_202248Z_licence_bc5e0b1 — Gateway licence + gateway packages after the schema fix

- **Date (UTC) / duration:** 2026-12-05T20:22:48Z / 137.7 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** bc5e0b14ff820205f772b3d344592212e004b939 / not recorded
- **Area / components under test:** licence (unit test)
- **Machine:** cloud container

## What was tested and why

internal/licence and internal/gateway, full packages

## How it was run

go vet ./... && go test ./internal/licence/ ./internal/gateway/ -count=1

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 0, skipped 0 (packages); exit code 0; duration 137.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `bc5e0b14ff82` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_202248Z_licence_bc5e0b1`
