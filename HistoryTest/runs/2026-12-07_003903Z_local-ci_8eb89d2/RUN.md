# 2026-12-07_003903Z_local-ci_8eb89d2 — PC local-ci on PR 664 after merging main: 4/4 pass

- **Date (UTC) / duration:** 2026-12-07T00:39:03Z / not recorded
- **Requested by / task or thread:** Pheonix
- **Commit / branch / PR:** 8eb89d2adf0955d302887c723cde3bfe7896ff65 / PR 664
- **Area / components under test:** local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

local-ci pass on Pheonix's PC for PR 664's merged head: test-all, desktop, volunteer-setup-ps1, scripts

## How it was run

scheduled local_ci.py pass on the PC (Windows)

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `8eb89d2adf09` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pass-003903Z.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_003903Z_local-ci_8eb89d2`
