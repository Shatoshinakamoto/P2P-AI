# 2026-11-14_185951Z_load_22386c2 — Load test, two Go nodes, 8 clients, 120 s (capacity mode)

- **Date (UTC) / duration:** 2026-11-14T18:59:51Z / not recorded
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 22386c23 / local/chaos-runs
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

Not described.

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `PC scratch folder of this thread (load-soak.sh --out)` on 2026-11-14T19:17:04Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

4,866 requests: 359 answered 200 (3.0 a second), 4,507 shed with 503 no_capacity, 0 errors. p50 10 ms, p95 18.5 ms, p99 19.5 ms. 0 quarantines, 9,079 busy refusals failed over. Go nodes answer in about 10 ms (Python nodes about 1 s, their heartbeat poll).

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
- `results/metrics-end.txt`: result file
- `results/report.json`: result file
- `results/stats.csv`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_185951Z_load_22386c2`
