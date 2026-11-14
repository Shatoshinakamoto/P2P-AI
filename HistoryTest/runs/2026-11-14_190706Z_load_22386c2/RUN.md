# 2026-11-14_190706Z_load_22386c2 — Chaos: node-b's mock Ollama killed at 60 s and started at 120 s, 1.5 req/s, Go nodes

- **Date (UTC) / duration:** 2026-11-14T19:07:06Z / not recorded
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 22386c23 / local/chaos-runs
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

Not described.

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `PC scratch folder of this thread (load-soak.sh --out)` on 2026-11-14T19:17:05Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

252 of 252 answered 200, 0 errors; node-b quarantined once. But 2 requests took 30.0 s (max 30,011 ms) and the window after the crash held only 22 requests instead of about 45.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Product finding: a request sent to node-b after its backend container vanished waited the Go node's 30 s connect timeout to the backend before the gateway failed over (gateway log duration_ms=30008, node_attempts=2). Fixed afterwards: the backend connect is bounded by 5 s (backendDialTimeout).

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
- `results/chaos.log`: result file
- `results/metrics-end.txt`: result file
- `results/report.json`: result file
- `results/stats.csv`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_190706Z_load_22386c2`
