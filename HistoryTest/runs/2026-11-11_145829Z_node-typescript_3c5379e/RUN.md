# 2026-11-11_145829Z_node-typescript_3c5379e — TypeScript node tests incl. sandbox run_job forwarding (fake runner on a Unix socket)

- **Date (UTC) / duration:** 2026-11-11T14:58:29Z / 6.3 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** 3c5379e29a8ea1bae91f3aa709fff61b3bac2f9f / local/tsrunner
- **Area / components under test:** node-typescript (unit test)
- **Machine:** cloud container

## What was tested and why

npm test (tsc + node --test) of P2P-AI-Nodes/TypeScript after adding run_job/cancel_run forwarding (test/sandbox.test.ts).

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 222, failed 0, skipped 0 (packages); exit code 0; duration 6.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `3c5379e29a8e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_145829Z_node-typescript_3c5379e`
