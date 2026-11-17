# 2026-11-17_091621Z_node-python_5bb4573 — bandit + semgrep on the tools_v1 change

- **Date (UTC) / duration:** 2026-11-17T09:16:21Z / 4.3 s
- **Requested by / task or thread:** tandemforge-client-thread
- **Commit / branch / PR:** 5bb4573f9cfe74db0281fcd981c2de1deb3e264c / claude/project-thread-c44h2m
- **Area / components under test:** node-python (scan test)
- **Machine:** cloud container

## What was tested and why

SAST of the new and changed Python node files and the e2e script.

## How it was run

bandit -q and semgrep p/python on the listed files.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 4.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `5bb4573f9cfe` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091621Z_node-python_5bb4573`
