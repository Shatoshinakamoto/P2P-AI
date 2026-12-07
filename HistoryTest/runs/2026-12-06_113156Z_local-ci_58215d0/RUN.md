# 2026-12-06_113156Z_local-ci_58215d0 — PC local-ci test-all re-run on PR 660 (M3a): pass

- **Date (UTC) / duration:** 2026-12-06T11:31:56Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 58215d0397e060ceca7fe7adb93369926dd3ee0d / PR 660
- **Area / components under test:** local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

manual re-run of local-ci test-all on PR 660 after the load timeout

## How it was run

python scripts\local_ci.py once --check test-all --force on the PC, hidden window, registry PATH

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

python scripts\local_ci.py once --repo Shatoshinakamoto/P2P-AI --check test-all --sha 58215d0397e060ceca7fe7adb93369926dd3ee0d --force

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pass-113156Z.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_113156Z_local-ci_58215d0`
