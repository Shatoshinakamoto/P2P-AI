# 2026-11-12_065700Z_load_2a44779 — One-hour soak: two Python nodes, 1.5 req/s, resource sampling every 60 s

- **Date (UTC) / duration:** 2026-11-12T06:57:00Z / 3660.0 s
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 2a447797 / local/load-test
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

First soak of the gateway -> attached node -> backend path, below capacity, to find leaks or drift (production-readiness: no soak test). Same stack as the load runs (gateway with the busy-node fix).

## How it was run

scripts/load-soak.sh --duration 3600 --concurrency 4 --rate 1.5 --window 300 --sample 60 -- --allow-status 429,503 --max-p95-ms 1500

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `PC scratch folder of this thread` on 2026-11-12T07:57:53Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

5,400 requests, 5,400 answered 200, 0 errors. p50 511 ms, p95 968 ms, p99 1,008 ms, max 1,033 ms; p95 per 5-minute window between 957 and 975 ms (no drift). Memory: gateway 13.4 MiB at start, 23.1 MiB peak, 18.6 MiB at the end; nodes flat at about 25 MiB; mocks below 37 MiB; process counts flat. 0 quarantines, 0 busy refusals, 0 in flight at the end.

passed 5400, failed 0, skipped not counted; duration 3660.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

error rate 0 and p95 under 1.5 s in every window; no memory or process growth

## How to reproduce

Check out commit `2a447797` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/load.log`: log of the run
- `logs/stack.log`: log of the run
- `logs/up.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/metrics-end.txt`: result file
- `results/report.json`: result file
- `results/stats.csv`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_065700Z_load_2a44779`
