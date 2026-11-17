# 2026-11-17_091512Z_contextpool_bee8953 — Context pool large-repo build (Go stdlib + cargo registry sources)

- **Date (UTC) / duration:** 2026-11-17T09:15:12Z / 76.1 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** bee89530dcc39d515c415935b6848facaf4af4c0 / not recorded
- **Area / components under test:** contextpool (integration test)
- **Machine:** cloud container

## What was tested and why

TestLargeRepoBuild on two large real source trees: caps, index size, load/search, speed, no-change rebuild

## How it was run

CONTEXTPOOL_LARGE_REPO=GOROOT/src:cargo registry src

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 1, skipped 0 (tests); exit code 1; duration 76.1 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `bee89530dcc3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091512Z_contextpool_bee8953`
