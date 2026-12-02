# 2026-12-02_021911Z_local-ci_9f2d0ee — PR 654 PC local-ci: test-all re-run passes

- **Date (UTC) / duration:** 2026-12-02T02:19:11Z / 971.0 s
- **Requested by / task or thread:** local-ci (owner's Windows PC)
- **Commit / branch / PR:** 9f2d0eeafbc21c560fcd04d7c1cc99e35dccef58 / PR 654
- **Area / components under test:** local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

One re-run of test-all for PR 654 after the compiler crash

## How it was run

manual local_ci.py once --check test-all --force

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped not counted; duration 971.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

python scripts\local_ci.py once --repo Shatoshinakamoto/P2P-AI --check test-all --sha 9f2d0eeafbc21c560fcd04d7c1cc99e35dccef58 --force

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/test-all-excerpt-2.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary-2.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-02_021911Z_local-ci_9f2d0ee`
