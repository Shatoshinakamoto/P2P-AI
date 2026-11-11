# 2026-11-10_115229Z_autopilot_fdca8cb — Autopilot end to end on the PC, real model (e9 on fdca8cb): report only

- **Date (UTC) / duration:** 2026-11-10T11:52:29Z / not recorded
- **Requested by / task or thread:** Design experimental autopilot and auto-improve; PC run launched by the Make P2P-AI production ready thread
- **Commit / branch / PR:** fdca8cb / not recorded
- **Area / components under test:** autopilot (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

The same end-to-end run as the e9 run on 62b8d4f, repeated on main fdca8cb, which added the check that the gateway's own Auto-approve (not the test harness) approves the mission's writes (#247), with the finish guard (#245) and progress scoring (#246).

## How it was run

Batch script run-autopilot-e2e9.cmd with the bundle ap9-fdca8cb.bundle (a copy of the script is in artifacts/). Only the result that was reported in the project at the time is recorded here.

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Reported result: 23 of 23 checks passed, qwen2.5-coder:7b on CPU in the bundled Ollama container. The raw logs used the shared file names logs\ap-* on the PC and were overwritten by the next run, so this record has no logs and the numbers cannot be re-checked from this folder.

passed 23, failed 0, skipped 0.

## Failures and analysis

None recorded.

## Verdict: pass

Reported as 23/23 by the thread that ran it; kept as a report because the evidence is lost.

## How to reproduce

Check out commit `fdca8cb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `artifacts/run-autopilot-e2e9.cmd`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-10_115229Z_autopilot_fdca8cb`
