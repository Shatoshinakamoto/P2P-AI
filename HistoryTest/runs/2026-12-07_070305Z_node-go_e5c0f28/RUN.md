# 2026-12-07_070305Z_node-go_e5c0f28 — Go node vet + tests on 665 after NR-15 merged in

- **Date (UTC) / duration:** 2026-12-07T07:03:05Z / 51.5 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** e5c0f28b6eff72cdae8ee192ccf363900d4b1ea3 / PR-665
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

whole Go node

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 7 (packages); exit code 0; duration 51.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `e5c0f28b6eff` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_070305Z_node-go_e5c0f28`
