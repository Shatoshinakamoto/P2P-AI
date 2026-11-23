# 2026-11-23_015839Z_load_f873d32 — PC real-model load, Go nodes, PR 622 (one status read in flight, guard GET pool): 150/150 answered, 0 guard refusals

- **Date (UTC) / duration:** 2026-11-23T01:58:39Z / not recorded
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** f873d326 / PR 622
- **Area / components under test:** load (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

PC confirmation of PR 622 after the 11-22 run (2026-11-22_194838Z_load_680f313) answered 73 of 1452 because abandoned Go status reads filled ollama-guard's in-flight slots. Model unloaded first so Go auto-load had to run. Approved by Pheonix on a decision card 2026-11-23 01:57Z; other PC threads confirmed Docker free.

## How it was run

Host Ollama 0.40.17 (qwen2.5-coder:7b) through ollama-guard, two Go nodes, Go gateway, 2 clients, 300 s, Docker Desktop 4.97.0 (engine 29.9.2). Checkout of f873d326 detached in the PC CI clone. Only a written report of this run is available here; raw logs stay on the PC (go4 folder).

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

180 requests, 150 ok (200), 30 refused 503 no_capacity (all in the first minute while the 7b model auto-loaded), 0 errors, error rate 0.0000, exit 0, VERDICT pass. p50 1230 ms, p95 3202 ms, p99 4279 ms, max 4542 ms. Per 60 s window ok: 58, 32, 30, 28, 30, 2 (partial). stack.log: auto-loaded 2, auto-load failed 0, GET /api/ps ok 486, GET /api/tags ok 112, POST /api/chat ok 150, POST /api/generate ok 2; guard refusals 0; did not heartbeat again 0, closed its held heartbeat 0, did not acknowledge a job 0; no 502. Node jobs: 150 completed, nothing else. Earlier Go runs: 11-17 2/50; 11-21 go2 105 ok, 26 errors, 546 refusals; 11-22 go3 73 ok, 17 errors, 564 refusals. After: compose stack down, model unloaded, ollama ps empty.

passed 150, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `f873d326` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_015839Z_load_f873d32`
