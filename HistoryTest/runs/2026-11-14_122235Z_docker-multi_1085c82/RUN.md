# 2026-11-14_122235Z_docker-multi_1085c82 — Multi-node Docker suite with two typescript nodes (Windows Docker Desktop)

- **Date (UTC) / duration:** 2026-11-14T12:22:35Z / 105.0 s
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 1085c822244051c7536039d5e8ff9753a84c1f50 (plus uncommitted changes) / local/multi-lang-load
- **Area / components under test:** docker-multi (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/p2p.py docker-multi with NODE_LANG=typescript: two nodes with their own mock Ollamas; routing by model, failover when a node's Ollama fails, fail closed when no node offers the model, a stopped node leaves routing, a restarted node keeps its identity. MASTER-TODO section 2: other node languages in Docker were open; Python had run only in the cloud.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 105.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `1085c8222440` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_122235Z_docker-multi_1085c82`
