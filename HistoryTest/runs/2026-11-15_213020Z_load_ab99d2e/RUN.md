# 2026-11-15_213020Z_load_ab99d2e — Chaos: node-b backend killed at 60 s and back at 120 s, cpp nodes, an attached node with nothing loaded serves nothing

- **Date (UTC) / duration:** 2026-11-15T21:30:20Z / 230.5 s
- **Requested by / task or thread:** Attached nodes with nothing loaded (enterprise-release thread)
- **Commit / branch / PR:** ab99d2e52ec754aaba8a547d1be0693a79499230 / local/attached-empty-models
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

The backend-crash chaos run with the fix that an attached node reporting nothing loaded serves no model (ab99d2e). In 2026-11-15_202308Z_load_23c9807 the gateway kept planning node-b during the outage: 45 requests met a refusal and a failover wait (p95 28 ms in the outage windows). Pass needs 0 errors, recovery in the last window, no failover waits during the outage, and outage p95 close to the other windows.

## How it was run

bash scripts/load-soak.sh --lang cpp --chaos backend --duration 180 --concurrency 4 --rate 1.5 --window 30 -- --allow-status 429,503 --max-error-rate 0.02 --require-recovery

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 230.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ab99d2e52ec7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/unloaded-cpp/chaos.log`: other evidence
- `artifacts/unloaded-cpp/load.log`: other evidence
- `artifacts/unloaded-cpp/metrics-end.txt`: other evidence
- `artifacts/unloaded-cpp/report.json`: other evidence
- `artifacts/unloaded-cpp/stack.log`: other evidence
- `artifacts/unloaded-cpp/stats.csv`: other evidence
- `artifacts/unloaded-cpp/up.log`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_213020Z_load_ab99d2e`
