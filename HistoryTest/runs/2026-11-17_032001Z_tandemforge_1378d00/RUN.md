# 2026-11-17_032001Z_tandemforge_1378d00 — TandemForge host-runner tests as an ordinary user (macOS adapter change)

- **Date (UTC) / duration:** 2026-11-17T03:20:01Z / 19.8 s
- **Requested by / task or thread:** TandemForge interop thread: macOS sandbox adapter
- **Commit / branch / PR:** 1378d00 / claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

Host-runner policy, runner, Windows- and macOS-helper tests as uid 65534 so the Linux sandbox escape tests run. Confirms the macOS changes to confine.py did not weaken the Linux sandbox.

## How it was run

run_as_nobody.sh: copy of packages/python and the venv in /tmp/tfn, setpriv to uid 65534.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 19.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `1378d00` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_032001Z_tandemforge_1378d00`
