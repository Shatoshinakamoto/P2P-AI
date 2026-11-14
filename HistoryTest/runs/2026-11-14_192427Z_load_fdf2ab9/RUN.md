# 2026-11-14_192427Z_load_fdf2ab9 — Chaos: gateway restarted at 90 s during load, Go nodes

- **Date (UTC) / duration:** 2026-11-14T19:24:27Z / 205.5 s
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** fdf2ab98ad047882c52137249232f959407340f0 / local/chaos-runs
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

A gateway restart under load: clients see errors only while it is down; keys survive, both nodes re-attach by themselves, and serving resumes. Error budget 5 %; the last full window must be served (--require-recovery). Keys are kept in GATEWAY_STATE_FILE.

## How it was run

bash scripts/load-soak.sh --lang go --chaos gateway --duration 180 --concurrency 4 --rate 1.5 --window 30 -- --allow-status 429,503 --max-error-rate 0.05 --require-recovery --out <dir>

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 205.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `fdf2ab98ad04` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/chaos-gateway/chaos.log`: other evidence
- `artifacts/chaos-gateway/load.log`: other evidence
- `artifacts/chaos-gateway/metrics-end.txt`: other evidence
- `artifacts/chaos-gateway/report.json`: other evidence
- `artifacts/chaos-gateway/stack.log`: other evidence
- `artifacts/chaos-gateway/stats.csv`: other evidence
- `artifacts/chaos-gateway/up.log`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_192427Z_load_fdf2ab9`
