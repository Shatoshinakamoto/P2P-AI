# 2026-11-14_190342Z_load_22386c2 — Chaos: node-b killed (SIGKILL) at 60 s and started at 120 s, 1.5 req/s, Go nodes

- **Date (UTC) / duration:** 2026-11-14T19:03:42Z / not recorded
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 22386c23 / local/chaos-runs
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

Not described.

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `PC scratch folder of this thread (load-soak.sh --out)` on 2026-11-14T19:17:05Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

272 of 272 answered 200, 0 errors, p95 16 ms in every 30 s window; node A served alone while node-b was down; 0 quarantines.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

none

## Verdict: pass

see results

## How to reproduce

Check out commit `22386c23` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/load.log`: log of the run
- `logs/stack.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/chaos.log`: result file
- `results/metrics-end.txt`: result file
- `results/report.json`: result file
- `results/stats.csv`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_190342Z_load_22386c2`
