# 2026-11-21_150252Z_load_29eced7 — PC real-model load, Python nodes, main 29eced7: 0 answered (status-read bound)

- **Date (UTC) / duration:** 2026-11-21T15:02:52Z / not recorded
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** 29eced74 / main
- **Area / components under test:** load (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-run of the 2026-11-17 real-model load to confirm the busy keep-alive fix (PR 592) on the PC.

## How it was run

Host Ollama (54 installed models) through ollama-guard, two Python nodes, Go gateway, 2 clients, 300 s.

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

2966 requests, 0 ok, 2966 refused with 503 no_capacity, 0 errors. The script printed VERDICT pass and exited 0 because 503 was an allowed status; recorded as fail. 0 false-departure gateway lines (no job ever reached a node).

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Host /api/tags took about 2.3 s (54 models); the nodes' 2 s status-read bound cut every read, so no reading was ever cached, auto-load never ran and no node advertised the model. 957 guard 429 refusals from the retries. Fixed in 9a1fd95 (30 s bound while nothing is cached) and load-soak now needs answers.

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `29eced74` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_150252Z_load_29eced7`
