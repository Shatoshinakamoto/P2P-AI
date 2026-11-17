# 2026-11-17_031855Z_tandemforge_1378d00 — TandemForge full Python suite with the macOS sandbox adapter

- **Date (UTC) / duration:** 2026-11-17T03:18:55Z / 66.4 s
- **Requested by / task or thread:** TandemForge interop thread: macOS sandbox adapter
- **Commit / branch / PR:** 1378d00 / claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

Full TandemForge backend suite after adding the macOS host-runner adapter (macsandbox.py, Seatbelt profile), trampoline macOS branches and launchctl/sandbox-exec on the deny floor. Checks nothing regressed on Linux and that the macOS profile builder behaves.

## How it was run

Linux cloud container, Python 3.13 venv, run as root from packages/python (escape tests skip as root; see the as-nobody run).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 66.4 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_031855Z_tandemforge_1378d00`
