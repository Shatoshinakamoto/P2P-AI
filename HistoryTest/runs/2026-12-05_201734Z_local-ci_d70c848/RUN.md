# 2026-12-05_201734Z_local-ci_d70c848 — PC local-ci on PR 656 head d70c848f (all failures are timeouts)

- **Date (UTC) / duration:** 2026-12-05T20:17:34Z / 0.0 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** d70c848f / PR 656 (merged)
- **Area / components under test:** local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Last PC pass on 656's final head

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

1/4 passed; desktop clippy passed; test-all, desktop cargo test and setup.ps1 --help all timed out

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.0 s.

## Failures and analysis

timeouts only; see log

## Verdict: invalid

The command ended with exit code 0.

## How to reproduce

Check out commit `d70c848f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `logs/pc-d70c.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_201734Z_local-ci_d70c848`
