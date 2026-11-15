# 2026-11-15_030425Z_selftrain_774cbca — Idle-lost mode, cloud: TypeScript node under full CPU load after the first-reading fix

- **Date (UTC) / duration:** 2026-11-15T03:04:25Z / not recorded
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 774cbca7 / claude/project-thread-wray30
- **Area / components under test:** selftrain (e2e test)
- **Machine:** cloud container

## What was tested and why

After 774cbca7 (the settling check waits for the node's first idle reading): the TypeScript node in window idle-lost mode with every CPU kept busy by shell loops.

## How it was run

4 busy loops (sh while :), then python3 scripts/selftrain_e2e.py --node typescript --expect-idle-lost window.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

13 passed, 0 failed. The original race (status before the first reading) did not happen again in this run, so this shows the fix does no harm under load; it does not prove the race is gone.

passed 13, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `774cbca7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/typescript3.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_030425Z_selftrain_774cbca`
