# 2026-11-23_033736Z_tandemforge-static_2afa99f — TandemForge static checks for P2P-AI account sign-in (A3)

- **Date (UTC) / duration:** 2026-11-23T03:37:36Z / 12.2 s
- **Requested by / task or thread:** Finish TandemForge and IDE thread
- **Commit / branch / PR:** 2afa99f / TandemForge claude/project-thread-w0i40c
- **Area / components under test:** tandemforge-static (scan test)
- **Machine:** cloud container

## What was tested and why

ruff check on the backend, ruff format on the changed Python files, tsc and eslint on the desktop app's new and changed files, npm audit (high and above).

## How it was run

/tmp/claude-0/sp/tf-a3-static.sh from the TandemForge root (script saved as an artifact).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped not counted; exit code 0; duration 12.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2afa99f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `artifacts/tf-a3-static.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_033736Z_tandemforge-static_2afa99f`
