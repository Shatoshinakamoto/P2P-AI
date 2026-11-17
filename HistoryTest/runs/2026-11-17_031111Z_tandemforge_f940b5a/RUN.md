# 2026-11-17_031111Z_tandemforge_f940b5a — semgrep on the host runner with the Windows adapter

- **Date (UTC) / duration:** 2026-11-17T03:11:11Z / 11.6 s
- **Requested by / task or thread:** TandemForge interop thread: Windows sandbox adapter
- **Commit / branch / PR:** f940b5a / claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (scan test)
- **Machine:** cloud container

## What was tested and why

SAST (semgrep) of tandemforge.hostrun (now including winsandbox.py) and p2pai_node.py after the Windows adapter change.

## How it was run

Linux cloud container, run from packages/python.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 11.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `f940b5a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_031111Z_tandemforge_f940b5a`
