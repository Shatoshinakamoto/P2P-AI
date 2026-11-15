# 2026-11-15_175800Z_load_8c66a44 — Diagnosis: a killed backend container's name takes about 4 s to fail to resolve on Docker Desktop

- **Date (UTC) / duration:** 2026-11-15T17:58:00Z / 15.0 s
- **Requested by / task or thread:** Backend-crash stall fix (enterprise-release thread)
- **Commit / branch / PR:** 8c66a441 / local/node-job-limits
- **Area / components under test:** load (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

Find the cause of the 10-30 s stall after a backend crash (chaos runs 2026-11-14). A probe container on the stack's network timed a lookup and a connect to mock-ollama-b before and after killing it.

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `PC scratch folder of this thread` on 2026-11-15T18:05:05Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Before: lookup 0.019 s, connect at once. After the kill: each lookup takes about 4 s (4.023 s, 3.977 s) and then fails. A node makes several backend calls per heartbeat and per job, each paying this, which explains the 10 and 30 s waits; the 5 s connect bound added on 2026-11-14 did not help because the time goes to the name lookup.

passed not counted, failed not counted, skipped not counted; duration 15.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

the measurement answered the question

## How to reproduce

Check out commit `8c66a441` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dnsprobe-copy.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dns-diag.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_175800Z_load_8c66a44`
