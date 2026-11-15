# 2026-11-15_032350Z_selftrain_6af7f1f — Idle-lost mode, cloud: Go and Python nodes after the timing fixes

- **Date (UTC) / duration:** 2026-11-15T03:23:50Z / not recorded
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 6af7f1fe / claude/project-thread-wray30
- **Area / components under test:** selftrain (e2e test)
- **Machine:** cloud container

## What was tested and why

After 6af7f1fe (up to 120 s for the first idle reading, the window closes 150 s after settling, poll up to 20 s for the reason after the abort): the Go and Python nodes in window idle-lost mode, in parallel.

## How it was run

python3 scripts/selftrain_e2e.py --node go|python --expect-idle-lost window

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Go 13 passed, 0 failed; Python 13 passed, 0 failed.

passed 26, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `6af7f1fe` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/go.log`: log of the run
- `logs/python.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_032350Z_selftrain_6af7f1f`
