# 2026-11-17_124409Z_contextpool_1f024b5 — Context pool unit tests and large-repo build after the rebuild fix

- **Date (UTC) / duration:** 2026-11-17T12:44:09Z / 89.7 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** 1f024b5f641a6c3535556b19b12b47cbbbf025d3 / not recorded
- **Area / components under test:** contextpool (integration test)
- **Machine:** cloud container

## What was tested and why

contextpool package incl. TestLargeRepoBuild on Go stdlib + cargo registry sources, after 1f024b5f

## How it was run

go test -v, CONTEXTPOOL_LARGE_REPO set, Go 1.27.4

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 20, failed 0, skipped 0 (tests); exit code 0; duration 89.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `1f024b5f641a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_124409Z_contextpool_1f024b5`
