# 2026-11-12_080500Z_peer-node_f3c9086 — setup.ps1 PC check after the Go node fix: chat checks hit a harness CRLF fault

- **Date (UTC) / duration:** 2026-11-12T08:05:00Z / not recorded
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** f3c90869 / local/setup-ps1-pc-check
- **Area / components under test:** peer-node (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Plan steps 1-5 with Windows PowerShell 5.1 after the Go node fix.

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `PC scratch folder of this thread` on 2026-11-12T08:16:48Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

24 passed, 4 failed. The node now advertises only llama3.2:1b. The four chat checks got 400 because Python's CRLF output left a carriage return in the API key header (harness fault, fixed in 03f85a60); a manual request with the same key returned the expected 503 before approval.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

harness fault in the chat checks

## How to reproduce

Check out commit `f3c90869` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pc2.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_080500Z_peer-node_f3c9086`
