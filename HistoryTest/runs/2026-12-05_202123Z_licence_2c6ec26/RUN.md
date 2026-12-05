# 2026-12-05_202123Z_licence_2c6ec26 — Node tests after LIC-7 licence_hint and LIC-10 pool refusal

- **Date (UTC) / duration:** 2026-12-05T20:21:23Z / 52.2 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 2c6ec269f35ff3ee6a3dcfac978d2db7c42df77d / not recorded
- **Area / components under test:** licence (unit test)
- **Machine:** cloud container

## What was tested and why

P2P-AI-Nodes Go internal/node (licence_hint reducer, licence pool refusal) and the rest

## How it was run

go vet ./... && go test ./... -count=1

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 7 (packages); exit code 0; duration 52.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2c6ec269f35f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_202123Z_licence_2c6ec26`
