# 2026-11-30_092759Z_local-ci-pr637_4c12185 — PC local-ci on PR 637 head 4c121858: 4 of 4 checks passed

- **Date (UTC) / duration:** 2026-11-30T09:27:59Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 4c121858 / PR 637
- **Area / components under test:** local-ci-pr637 (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

All four local-ci checks (test-all: every Go, Python and other suite of scripts/test-all.ps1; desktop app build, clippy and tests; setup.ps1; scripts) on the PR head with the Windows backends, OS-named tools, universal copy and container, and the codex-elevated record test.

## How it was run

local_ci.py on the owner's PC (scheduled task); logs copied from its runs folder.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

test-all passed 2 steps (26m45s); desktop passed 8 steps (17m04s); volunteer-setup-ps1 passed 1 step (1m29s); scripts passed 1 step (7s). The two real-tool gateway tests that timed out under load on 69adafdd passed here.

passed 4, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

Record of truth for PR 637 before merge.

## How to reproduce

Check out commit `4c121858` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/desktop.log`: log of the run
- `logs/scripts.log`: log of the run
- `logs/test-all.log`: log of the run
- `logs/volunteer-setup-ps1.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_092759Z_local-ci-pr637_4c12185`
