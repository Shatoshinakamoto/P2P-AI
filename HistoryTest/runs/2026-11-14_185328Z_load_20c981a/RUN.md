# 2026-11-14_185328Z_load_20c981a — Chaos: node-b killed (SIGKILL) at 60 s and started at 120 s during 1.5 req/s load, Go nodes

- **Date (UTC) / duration:** 2026-11-14T18:53:28Z / 72.3 s
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 20c981a42d581768c0e906c8c2d0e0c81da8bb4b / local/chaos-runs
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

A node crash under load: requests must keep being served or shed by the other node, the crashed node must leave routing, and come back after it restarts. Error budget 2 % (jobs in flight on the killed node).

## How it was run

bash scripts/load-soak.sh --lang go --chaos node --duration 180 --concurrency 4 --rate 1.5 --window 30 -- --allow-status 429,503 --max-error-rate 0.02 --out <dir>

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 3; duration 72.3 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 3.

## How to reproduce

Check out commit `20c981a42d58` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/chaos-node/stack.log`: other evidence
- `artifacts/chaos-node/up.log`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_185328Z_load_20c981a`
