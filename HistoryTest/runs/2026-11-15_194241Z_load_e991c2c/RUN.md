# 2026-11-15_194241Z_load_e991c2c — Chaos: node-b backend killed at 60 s and back at 120 s, cpp nodes, gateway with the failover wait

- **Date (UTC) / duration:** 2026-11-15T19:42:41Z / 221.9 s
- **Requested by / task or thread:** Gateway failover wait after a node fault (enterprise-release thread)
- **Commit / branch / PR:** e991c2c6e04983b68aee99236fdae750961205c0 / local/failover-when-full
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

The backend-crash chaos run on cpp nodes again, now with the gateway failover wait (after a node fault a request waits up to 2 s for a node that is only full). The same run before it (2026-11-15) answered 1 (C++) or 2 (TypeScript) requests 502 with node_attempts=1. Pass needs 0 errors (no 502) and recovery in the last window; the TypeScript worst-latency finding is separate.

## How it was run

bash scripts/load-soak.sh --lang cpp --chaos backend --duration 180 --concurrency 4 --rate 1.5 --window 30 -- --allow-status 429,503 --max-error-rate 0.02 --require-recovery

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 221.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `e991c2c6e049` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/failover-wait-cpp/chaos.log`: other evidence
- `artifacts/failover-wait-cpp/load.log`: other evidence
- `artifacts/failover-wait-cpp/metrics-end.txt`: other evidence
- `artifacts/failover-wait-cpp/report.json`: other evidence
- `artifacts/failover-wait-cpp/stack.log`: other evidence
- `artifacts/failover-wait-cpp/stats.csv`: other evidence
- `artifacts/failover-wait-cpp/up.log`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_194241Z_load_e991c2c`
