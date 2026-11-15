# 2026-11-15_185143Z_load_15458df — Chaos: node-b's backend killed at 60 s and back at 120 s, typescript nodes with the backend breaker

- **Date (UTC) / duration:** 2026-11-15T18:51:43Z / 208.8 s
- **Requested by / task or thread:** Backend breaker in the TypeScript, Rust and C++ nodes (enterprise-release thread)
- **Commit / branch / PR:** 15458df62f8f661b27b8b9b9039cb2f3c1c797b4 / local/breaker-ts-rust-cpp
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

The backend-crash chaos run of 2026-11-15_180114Z_load_0ffd56b (Go nodes) on typescript nodes, which now have the same backend breaker. Before it, requests a node took right after its backend crashed waited 10 to 30 s. Pass needs 0 errors, recovery in the last window, and no request slower than 6 s.

## How it was run

bash scripts/load-soak.sh --lang typescript --chaos backend --duration 180 --concurrency 4 --rate 1.5 --window 30 -- --allow-status 429,503 --max-error-rate 0.02 --require-recovery

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 208.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `15458df62f8f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/breaker-backend-typescript/chaos.log`: other evidence
- `artifacts/breaker-backend-typescript/load.log`: other evidence
- `artifacts/breaker-backend-typescript/metrics-end.txt`: other evidence
- `artifacts/breaker-backend-typescript/report.json`: other evidence
- `artifacts/breaker-backend-typescript/stack.log`: other evidence
- `artifacts/breaker-backend-typescript/stats.csv`: other evidence
- `artifacts/breaker-backend-typescript/up.log`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_185143Z_load_15458df`
