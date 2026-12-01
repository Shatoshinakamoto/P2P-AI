# 2026-12-01_150151Z_node-go_c3f9a12 — PC: TestJobLimitsHold x60 with the live-children probe fix

- **Date (UTC) / duration:** 2026-12-01T15:01:51Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** c3f9a12 / PR 649
- **Area / components under test:** node-go (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

flaky Windows job-limit test before and after the fix

## How it was run

go test ./internal/sandbox -run TestJobLimitsHold$ -count=10 (before) and -count=30 twice (after), in a scratch worktree at 5723a50c + patch

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Before (5723a50c): 9 pass, 1 fail (started=5, limit 4). After (c3f9a12 patch): 30/30 and 30/30 pass.

passed 60, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `c3f9a12` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_150151Z_node-go_c3f9a12`
