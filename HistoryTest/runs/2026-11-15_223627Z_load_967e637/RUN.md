# 2026-11-15_223627Z_load_967e637 — Chaos: node-b link with 200 ms delay and 5 % loss from 60 s to 120 s, python nodes, fading slow-start penalty

- **Date (UTC) / duration:** 2026-11-15T22:36:27Z / 206.7 s
- **Requested by / task or thread:** Link delay and loss chaos run (enterprise-release thread)
- **Commit / branch / PR:** 967e637acb58a02ec9e881a9aa32eeff52404070 / local/latency-decay
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

The link-delay run again with the fading slow-start penalty (967e637). In the first runs (2026-11-15_222042Z_load_97e3ba6, 2026-11-15_222418Z_load_97e3ba6) node-b got 1 and 0 of about 90 requests in the minute after the delay ended. Pass needs an error rate of at most 2 %, recovery in the last window, and node-b taking a share of the work again in the last minute.

## How it was run

bash scripts/load-soak.sh --lang python --chaos delay --duration 180 --concurrency 4 --rate 1.5 --window 30 -- --allow-status 429,503 --max-error-rate 0.02 --require-recovery

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 206.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `967e637acb58` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/delay2-python/chaos.log`: other evidence
- `artifacts/delay2-python/load.log`: other evidence
- `artifacts/delay2-python/metrics-end.txt`: other evidence
- `artifacts/delay2-python/netem-build.log`: other evidence
- `artifacts/delay2-python/report.json`: other evidence
- `artifacts/delay2-python/stack.log`: other evidence
- `artifacts/delay2-python/stats.csv`: other evidence
- `artifacts/delay2-python/up.log`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_223627Z_load_967e637`
