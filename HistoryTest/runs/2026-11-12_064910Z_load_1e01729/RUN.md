# 2026-11-12_064910Z_load_1e01729 — Load test before the fix: two Python nodes, 8 clients, 120 s (fails: nodes quarantined)

- **Date (UTC) / duration:** 2026-11-12T06:49:10Z / 120.4 s
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 1e01729e / local/load-test (test harness at 1e01729e)
- **Area / components under test:** load (other test)
- **Machine:** user PC (Windows)

## What was tested and why

First concurrent load run of the gateway -> attached node -> backend path (production-readiness: no load test). deploy/compose.yml + compose.multi.yml + compose.load.yml on Docker Desktop: Go gateway built from main 1e01729e, two Python nodes, two test-only mock Ollamas, per-key and per-IP limits raised (capacity mode). 8 keep-alive clients, mixed streaming, 120 s.

## How it was run

docker compose -p p2p-load -f deploy/compose.yml -f deploy/compose.multi.yml -f deploy/compose.load.yml --env-file <throwaway env> up --build --wait; then scripts/load_test.py (uncommitted harness on top of 1e01729e) --gateway http://127.0.0.1:18080 --model mock-model:1b --concurrency 8 --duration 120 --keys 2 --window 10.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 120.4 s.

## Failures and analysis

Product fault in the Go gateway. Each Python node allows 60 jobs a minute and 2 at once; above that it answers resource_exhausted. The attached-node path turns that into HTTP 503 and callNonStream/callStream count every 5xx as a fault, so after 3 refusals in a row the node is quarantined for 30 s (GATEWAY_NODE_QUARANTINE_SEC). Both nodes reach their limit together, both are quarantined, and the model answers 503 no_capacity until the quarantine ends; then the cycle repeats. Confirmed with POST /v1/admin/scheduler/explain during the run (both nodes 'node is quarantined') and with the 502 body 'node error 503'.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out 1e01729e, add scripts/load_test.py and deploy/compose.load.yml from branch local/load-test, start the stack as above, run the same load_test.py command.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_064910Z_load_1e01729`
