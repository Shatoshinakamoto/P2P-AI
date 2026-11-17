# 2026-11-17_034053Z_tandemforge_06bc376 — TandemForge host-runner and session tests as an ordinary user

- **Date (UTC) / duration:** 2026-11-17T03:40:53Z / 34.7 s
- **Requested by / task or thread:** TandemForge interop thread: phase 5a process sessions
- **Commit / branch / PR:** 06bc376 / claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

Policy, runner, session, Windows- and macOS-helper tests as uid 65534 so the host-os escape tests (including the session escape test) run.

## How it was run

run_as_nobody.sh (setpriv to uid 65534, copies in /tmp/tfn).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 34.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `06bc376` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_034053Z_tandemforge_06bc376`
