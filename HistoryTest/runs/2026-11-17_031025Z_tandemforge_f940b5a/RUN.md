# 2026-11-17_031025Z_tandemforge_f940b5a — TandemForge host-runner tests as an ordinary user (Windows adapter change)

- **Date (UTC) / duration:** 2026-11-17T03:10:25Z / 20.0 s
- **Requested by / task or thread:** TandemForge interop thread: Windows sandbox adapter
- **Commit / branch / PR:** f940b5a / claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

Host-runner policy, runner and Windows-helper tests as the unprivileged nobody user, so the Linux sandbox escape tests actually run (the runner refuses root). Confirms the Windows adapter wiring did not weaken the Linux sandbox.

## How it was run

Copy of packages/python and the venv in /tmp/tfn, run with setpriv as uid 65534 by run_as_nobody.sh (copy in this run's command.txt).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 20.0 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_031025Z_tandemforge_f940b5a`
