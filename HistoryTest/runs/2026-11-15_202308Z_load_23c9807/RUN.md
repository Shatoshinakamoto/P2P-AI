# 2026-11-15_202308Z_load_23c9807 — Chaos: node-b backend killed at 60 s and back at 120 s, cpp nodes with the node DNS bound (dns_opt)

- **Date (UTC) / duration:** 2026-11-15T20:23:08Z / 220.1 s
- **Requested by / task or thread:** TypeScript node stall after a backend crash (enterprise-release thread)
- **Commit / branch / PR:** 23c980730b0bc2a7d26850d44a9a0df9e116ca23 / local/ts-crash-stall
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

The backend-crash chaos run with dns_opt timeout:1 attempts:2 on the node service (deploy/compose.yml). Before it the first lookup of the stopped backend name took 4 to 8 s, so the worst request was 7.3 s with TypeScript nodes and 3.4 s with C++ nodes. Pass needs 0 errors, recovery in the last window, and no request slower than 4 s. This rerun adds the 5-50 ms failover re-plan pause (23c9807); the outage windows of 2026-11-15_201455Z_load_4fc3c25 had p95 63 ms from flat 50 ms pauses.

## How it was run

bash scripts/load-soak.sh --lang cpp --chaos backend --duration 180 --concurrency 4 --rate 1.5 --window 30 -- --allow-status 429,503 --max-error-rate 0.02 --require-recovery

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 220.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `23c980730b0b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dns-opt2-cpp/chaos.log`: other evidence
- `artifacts/dns-opt2-cpp/load.log`: other evidence
- `artifacts/dns-opt2-cpp/metrics-end.txt`: other evidence
- `artifacts/dns-opt2-cpp/report.json`: other evidence
- `artifacts/dns-opt2-cpp/stack.log`: other evidence
- `artifacts/dns-opt2-cpp/stats.csv`: other evidence
- `artifacts/dns-opt2-cpp/up.log`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_202308Z_load_23c9807`
