# 2026-11-17_005613Z_tandemforge_908285c — TandemForge suite with the host runner (ADR-0006 phase 4), as root

- **Date (UTC) / duration:** 2026-11-17T00:56:13Z / 66.7 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 908285c / not recorded
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

Whole TandemForge Python suite at 908285c, including the new tests/test_hostrun_policy.py (policy, deny floor, inline code, scopes, protected list, run_job spec) and tests/test_hostrun_runner.py (runner API, envelopes, policy-only jobs through the real trampoline, node wiring and API). As root the host-os escape tests skip by design (the runner refuses root); they are run as an ordinary user in a separate run.

## How it was run

tfvenv python -m pytest -q in packages/python

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 66.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `908285c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_005613Z_tandemforge_908285c`
