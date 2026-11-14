# 2026-11-14_192101Z_load_fdf2ab9 — Chaos: node-b's backend (mock Ollama) killed at 60 s and started at 120 s during load, Go nodes

- **Date (UTC) / duration:** 2026-11-14T19:21:01Z / 205.2 s
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** fdf2ab98ad047882c52137249232f959407340f0 / local/chaos-runs
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

A model backend crash under load: the gateway must fail over to the other node and keep serving. Error budget 2 %.

## How it was run

bash scripts/load-soak.sh --lang go --chaos backend --duration 180 --concurrency 4 --rate 1.5 --window 30 -- --allow-status 429,503 --max-error-rate 0.02 --require-recovery --out <dir>

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 205.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `fdf2ab98ad04` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/chaos-backend/chaos.log`: other evidence
- `artifacts/chaos-backend/load.log`: other evidence
- `artifacts/chaos-backend/metrics-end.txt`: other evidence
- `artifacts/chaos-backend/report.json`: other evidence
- `artifacts/chaos-backend/stack.log`: other evidence
- `artifacts/chaos-backend/stats.csv`: other evidence
- `artifacts/chaos-backend/up.log`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_192101Z_load_fdf2ab9`
