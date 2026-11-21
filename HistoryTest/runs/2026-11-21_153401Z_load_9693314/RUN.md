# 2026-11-21_153401Z_load_9693314 — PC real-model load, Go nodes, with the cold-read bound: 105 of 131, 26 x 502 from guard rate limit

- **Date (UTC) / duration:** 2026-11-21T15:34:01Z / not recorded
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** 96933140 / claude/project-thread-s7n6l5
- **Area / components under test:** load (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Same as the Python run, with Go nodes.

## How it was run

As before, --lang go; the model was still resident from the Python run.

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

844 requests, 105 ok, 713 refused with 503, 26 errors (502 upstream_error, node_attempts=1), error rate 0.0308 > 0.02, exit 1. p50 1500 ms, p95 4823 ms. stack.log: did not heartbeat again 0, closed its held heartbeat 0, did not acknowledge a job 1; guard refused 499 GETs and 47 POSTs with 429; 'auto-load failed' 40 times (no reason logged). On 2026-11-17: 2 of 50.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

No heartbeat-related failure. The 502s came from ollama-guard's token bucket (GUARD_RATE 20/s, burst 40) refusing chat POSTs with 429 while the Go nodes polled /api/ps heavily; Go auto-load failed for the same reason. Open follow-up: Go node status polling rate, and log the auto-load error.

## Verdict: fail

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_153401Z_load_9693314`
