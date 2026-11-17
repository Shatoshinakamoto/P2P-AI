# 2026-11-17_030911Z_tandemforge_f940b5a — TandemForge full Python suite with the Windows sandbox adapter

- **Date (UTC) / duration:** 2026-11-17T03:09:11Z / 66.7 s
- **Requested by / task or thread:** TandemForge interop thread: Windows sandbox adapter
- **Commit / branch / PR:** f940b5a / claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

Full TandemForge backend suite after adding the Windows host-runner adapter (winsandbox.py), Windows policy rules (.exe only, case-insensitive paths) and grant revocation on node stop. Checks nothing regressed on Linux and that the Windows helpers (struct layouts, quoting, env block, job limits, ACL plan, grant records) behave.

## How it was run

Linux cloud container, Python 3.13 venv, run as root from packages/python (host-runner escape tests skip as root; see the as-nobody run).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 66.7 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_030911Z_tandemforge_f940b5a`
