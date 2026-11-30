# 2026-11-30_085117Z_local-ci-other_69adafd — PC local-ci desktop, volunteer-setup-ps1 and scripts on PR 637 head 69adafdd

- **Date (UTC) / duration:** 2026-11-30T08:51:17Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 69adafdd / PR 637
- **Area / components under test:** local-ci-other (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

The three other local-ci checks of the run whose test-all is archived under local-ci-test-all (desktop app build, clippy and tests; setup.ps1 checks; scripts checks).

## How it was run

local_ci.py on the owner's PC; logs copied from its runs folder.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

desktop passed 8 steps (13m28s); volunteer-setup-ps1 passed 1 step (21s); scripts passed 1 step (6s).

passed 3, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

Record of truth for PR 637.

## How to reproduce

Check out commit `69adafdd` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/desktop.log`: log of the run
- `logs/scripts.log`: log of the run
- `logs/volunteer-setup-ps1.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_085117Z_local-ci-other_69adafd`
