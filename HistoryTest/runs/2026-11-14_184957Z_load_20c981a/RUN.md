# 2026-11-14_184957Z_load_20c981a — Load test, two Go nodes, 32 clients on one key, gateway default limits (shedding mode)

- **Date (UTC) / duration:** 2026-11-14T18:49:57Z / 0.1 s
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 20c981a42d581768c0e906c8c2d0e0c81da8bb4b / local/chaos-runs
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

With the gateway's own per-key and per-IP limits, overload must be answered with 429 or 503 only: no other 5xx, no timeouts, no dropped connections (error budget 0).

## How it was run

bash scripts/load-soak.sh --mode shedding --lang go --duration 60 --concurrency 32 --keys 1 --window 10 -- --allow-status 429,503 --max-error-rate 0 --out <dir>

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 0.1 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `20c981a42d58` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_184957Z_load_20c981a`
