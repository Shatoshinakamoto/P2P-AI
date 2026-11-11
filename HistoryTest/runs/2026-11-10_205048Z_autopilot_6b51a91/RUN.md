# 2026-11-10_205048Z_autopilot_6b51a91 — Autopilot end to end on the PC, 3B model (e10 on 6b51a91): report only

- **Date (UTC) / duration:** 2026-11-10T20:50:48Z / not recorded
- **Requested by / task or thread:** Design experimental autopilot and auto-improve; PC run launched by the Make P2P-AI production ready thread
- **Commit / branch / PR:** 6b51a91 / not recorded
- **Area / components under test:** autopilot (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

End-to-end Autopilot run with a small 3B model, to see whether the helpers for small models (task list, nudges, retry budgets, assist-call cap #251) let it finish a mission.

## How it was run

Batch script run-autopilot-e2e10.cmd with the bundle ap10-6b51a91.bundle (a copy of the script is in artifacts/). Only the result that was reported in the project at the time is recorded here.

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Reported result: 24 of 25 checks passed; the mission ended completed with reason checks_passed after 3 tasks, 7 writes auto-approved. The raw logs were overwritten by later runs on the PC, so this record has no logs.

passed 24, failed 1, skipped 0.

## Failures and analysis

The one failing check was 'event log: the hash chain verifies and the dossier names its head' (values None). Analysis: test-setup fault, not a product fault. The stack reused a p2p-ai/node:dev image that carried a newer smoke script than the gateway under test; that script checks the signed event log (added later, #263), which this gateway build does not have. Fixed in #286: the test services build their image from the same checkout.

## Verdict: partial

One of 25 checks failed because the test script was newer than the build under test; the product checks passed. Kept as partial, and as a report because the logs are lost.

## How to reproduce

Check out commit `6b51a91` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `artifacts/run-autopilot-e2e10.cmd`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-10_205048Z_autopilot_6b51a91`
