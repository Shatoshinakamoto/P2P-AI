# 2026-11-21_160341Z_busy-heartbeat_e2a46c4 — Go node /api/ps reads through ollama-guard, before (96933140) and after (e2a46c4) sharing status reads

- **Date (UTC) / duration:** 2026-11-21T16:03:41Z / not recorded
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** e2a46c40 / claude/project-thread-s7n6l5
- **Area / components under test:** busy-heartbeat (e2e test)
- **Machine:** cloud container

## What was tested and why

Measure how many status reads two Go nodes send through the guard for the same load, before and after StatusFresh/shared reads.

## How it was run

Both checkouts ran busy_heartbeat_e2e.py --node go --mock-busy 3 --mock-tags-ms 2300 --mock-no-stall --guard --clients 8 --requests 40 --keep with the same new script, mock and guard; counted the guard's ok lines per path.

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Before: 40/40 answered in 42 s, 186 GET /api/ps, 2 GET /api/tags, 40 POST /api/chat, 0 refused. After: 40/40 in 39 s, 58 GET /api/ps (3.2x fewer), 2 GET /api/tags, 40 POST /api/chat, 0 refused. The cloud run did not reach the PC's >20/s bursts, so it shows the read reduction, not the PC failure.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `e2a46c40` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_160341Z_busy-heartbeat_e2a46c4`
