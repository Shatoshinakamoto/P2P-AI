# 2026-11-22_194838Z_load_680f313 — PC real-model load, Go nodes, main 680f313 (PR 605): pass verdict, 73 answered, guard in-flight refusals remain

- **Date (UTC) / duration:** 2026-11-22T19:48:38Z / not recorded
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** 680f3134 / main
- **Area / components under test:** load (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

PC confirmation of PR 605 (shared Go status reads, cold-read bound) with two Go nodes behind ollama-guard; model unloaded first so Go auto-load had to run.

## How it was run

Host Ollama (54 models) through ollama-guard, two Go nodes, Go gateway, 2 clients, 300 s.

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

1452 requests, 73 ok, 1362 refused with 503 no_capacity (spread over the whole run), 17 errors (502 upstream_error), error rate 0.0117, exit 0, VERDICT pass. p50 957 ms, p95 4078 ms. stack.log: auto-loaded 2, auto-load failed 0, GET /api/ps ok 242 (499+816 on 11-21), GET /api/tags ok 10, POST /api/chat ok 75; guard refusals 564, all 'too many requests in flight' (559 GET, 5 POST), none for the rate limit; did not heartbeat again 0, closed its held heartbeat 0, did not acknowledge a job 4 (two pairs). Node jobs: 73 completed, 10 permission_denied, 5 internal, 5 cancelled, 1 resource_exhausted.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

The rate-limit flood is gone and Go auto-load works, but the guard's in-flight limit (8, shared by both nodes' status reads and chats) refused status reads; a refused read made the node report no loaded model (no_capacity) and fail job policy checks (permission_denied, 502). Recorded partial: verdict pass, but 94 percent of requests were refused.

## Verdict: partial

No reason recorded.

## How to reproduce

Check out commit `680f3134` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-22_194838Z_load_680f313`
