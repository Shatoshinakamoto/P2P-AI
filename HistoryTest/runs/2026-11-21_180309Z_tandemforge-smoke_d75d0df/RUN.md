# 2026-11-21_180309Z_tandemforge-smoke_d75d0df — TandemForge browser smoke test after R5 UI changes

- **Date (UTC) / duration:** 2026-11-21T18:03:09Z / 40.9 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** d75d0df / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-smoke (e2e test)
- **Machine:** cloud container

## What was tested and why

All 16 pages load with no page error, console error or failed API call.

## How it was run

npm run smoke against the same backend

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 16, failed 0, skipped 0 (packages); exit code 0; duration 40.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d75d0df` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_180309Z_tandemforge-smoke_d75d0df`
