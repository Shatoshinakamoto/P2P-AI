# 2026-11-15_180114Z_load_0ffd56b — Chaos: node-b's backend killed at 60 s and back at 120 s, Go nodes with the backend breaker

- **Date (UTC) / duration:** 2026-11-15T18:01:14Z / 212.5 s
- **Requested by / task or thread:** Backend-crash stall fix (enterprise-release thread)
- **Commit / branch / PR:** 0ffd56b3da61c8583a4c0e96828624bf42de9b4d / local/node-job-limits
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

Same run as 2026-11-14_192101Z_load_fdf2ab9 (two requests waited 10 s and 30 s before failover) on the Go node with the backend breaker: after the first failed backend call the node fails every backend call at once, reports no loaded model and refuses jobs with unavailable. Pass needs 0 errors, recovery in the last window, and no request slower than 6 s.

## How it was run

bash scripts/load-soak.sh --lang go --chaos backend --duration 180 --concurrency 4 --rate 1.5 --window 30 -- --allow-status 429,503 --max-error-rate 0.02 --require-recovery

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 212.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `0ffd56b3da61` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/breaker-backend/chaos.log`: other evidence
- `artifacts/breaker-backend/load.log`: other evidence
- `artifacts/breaker-backend/metrics-end.txt`: other evidence
- `artifacts/breaker-backend/report.json`: other evidence
- `artifacts/breaker-backend/stack.log`: other evidence
- `artifacts/breaker-backend/stats.csv`: other evidence
- `artifacts/breaker-backend/up.log`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_180114Z_load_0ffd56b`
