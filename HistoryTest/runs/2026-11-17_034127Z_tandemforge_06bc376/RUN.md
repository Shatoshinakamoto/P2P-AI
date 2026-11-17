# 2026-11-17_034127Z_tandemforge_06bc376 — bandit on the host runner with process sessions

- **Date (UTC) / duration:** 2026-11-17T03:41:27Z / 0.6 s
- **Requested by / task or thread:** TandemForge interop thread: phase 5a process sessions
- **Commit / branch / PR:** 06bc376 / claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (scan test)
- **Machine:** cloud container

## What was tested and why

SAST (bandit) of tandemforge.hostrun (now with session.py) and p2pai_node.py.

## How it was run

Linux cloud container, from packages/python.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 0.6 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `06bc376` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_034127Z_tandemforge_06bc376`
