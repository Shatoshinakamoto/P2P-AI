# 2026-11-15_222418Z_load_97e3ba6 — Chaos: node-b link with 200 ms delay and 5 % loss from 60 s to 120 s, python nodes

- **Date (UTC) / duration:** 2026-11-15T22:24:18Z / 206.0 s
- **Requested by / task or thread:** Link delay and loss chaos run (enterprise-release thread)
- **Commit / branch / PR:** 97e3ba603232534fc20a1228d4a589f33b175dde / local/chaos-delay
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

First link-delay run (load-soak.sh --chaos delay, new): tc netem gives node-b 200 ms +-50 ms of delay and 5 % packet loss for 60 s while 4 clients send 1.5 req/s. Shows what a slow, lossy link to one node costs: errors, latency of requests served by node-b, whether the scheduler moves work to the faster node (latency score), and recovery. Pass needs an error rate of at most 2 % and recovery in the last window.

## How it was run

bash scripts/load-soak.sh --lang python --chaos delay --duration 180 --concurrency 4 --rate 1.5 --window 30 -- --allow-status 429,503 --max-error-rate 0.02 --require-recovery

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 206.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `97e3ba603232` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/delay-python/chaos.log`: other evidence
- `artifacts/delay-python/load.log`: other evidence
- `artifacts/delay-python/metrics-end.txt`: other evidence
- `artifacts/delay-python/netem-build.log`: other evidence
- `artifacts/delay-python/report.json`: other evidence
- `artifacts/delay-python/stack.log`: other evidence
- `artifacts/delay-python/stats.csv`: other evidence
- `artifacts/delay-python/up.log`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_222418Z_load_97e3ba6`
