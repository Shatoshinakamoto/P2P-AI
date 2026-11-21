# 2026-11-21_152828Z_load_9693314 — PC real-model load, Python nodes, with the cold-read bound: 110 of 110 answered

- **Date (UTC) / duration:** 2026-11-21T15:28:28Z / not recorded
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** 96933140 / claude/project-thread-s7n6l5
- **Area / components under test:** load (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

PC confirmation of the busy keep-alive fix plus the 30 s cold-read bound (9a1fd95).

## How it was run

As before, branch head 96933140; load-soak now passes --min-ok-rps 0.01.

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

894 requests, 110 ok, 784 refused with 503 (all in the first ~90 s while the 7b model loaded), 0 errors, error rate 0. p50 2144 ms, p95 4808 ms, max 5074 ms. stack.log: auto-loaded 2, did not heartbeat again 0, did not acknowledge a job 0, closed its held heartbeat 0, 502 0, guard 429 0. On 2026-11-17: 9 of 103.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `96933140` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_152828Z_load_9693314`
