# 2026-11-11_184701Z_autopilot_b486a0e — Smoke script compiles after the write-guard counters; eval tasks sound

- **Date (UTC) / duration:** 2026-11-11T18:47:01Z / 0.6 s
- **Requested by / task or thread:** Design experimental autopilot and auto-improve
- **Commit / branch / PR:** b486a0ef25fa15d62701d248b4e5bd5170a0e2f3 (plus uncommitted changes) / claude/project-thread-nnbpxn
- **Area / components under test:** autopilot (unit test)
- **Machine:** cloud container

## What was tested and why

deploy/smoke_autopilot.py now saves the agent runs of unfinished missions and counts write-guard events. Only the script changed: cloud check is compile plus sound eval tasks; the new lines can only be exercised on a real stack (next PC round).

## How it was run

py_compile of the script, then scripts/check_autopilot_evals.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 0 (packages); exit code 0; duration 0.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -m py_compile deploy/smoke_autopilot.py && python3 scripts/check_autopilot_evals.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_184701Z_autopilot_b486a0e`
