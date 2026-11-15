# 2026-11-15_211127Z_load_a89ef66 — Chaos: node-b disconnected at 60 s and reconnected at 120 s, python nodes, gateway with the acknowledgement timeout and 

- **Date (UTC) / duration:** 2026-11-15T21:11:27Z / 206.3 s
- **Requested by / task or thread:** Network partition chaos run (enterprise-release thread)
- **Commit / branch / PR:** a89ef664eda30f8e345f29551515612f977b8b27 / local/chaos-partition
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

The network-partition run again with the gateway acknowledgement timeout (GATEWAY_NODE_ACK_TIMEOUT_SEC, default 5 s) and the rule that a node which asked to be held and does not heartbeat again within that timeout plus its hold counts as gone (a89ef66). Before them, the requests sent to node-b right after it lost its network waited 30 s. Pass needs an error rate of at most 2 %, recovery in the last window, and no request slower than 7 s.

## How it was run

bash scripts/load-soak.sh --lang python --chaos partition --duration 180 --concurrency 4 --rate 1.5 --window 30 -- --allow-status 429,503 --max-error-rate 0.02 --require-recovery

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 206.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `a89ef664eda3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/partition3-python/chaos.log`: other evidence
- `artifacts/partition3-python/load.log`: other evidence
- `artifacts/partition3-python/metrics-end.txt`: other evidence
- `artifacts/partition3-python/report.json`: other evidence
- `artifacts/partition3-python/stack.log`: other evidence
- `artifacts/partition3-python/stats.csv`: other evidence
- `artifacts/partition3-python/up.log`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_211127Z_load_a89ef66`
