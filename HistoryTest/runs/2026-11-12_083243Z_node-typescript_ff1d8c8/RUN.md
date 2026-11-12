# 2026-11-12_083243Z_node-typescript_ff1d8c8 — Nodes report only served models (TypeScript)

- **Date (UTC) / duration:** 2026-11-12T08:32:43Z / 12.2 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** ff1d8c891af9564f1884e0c20c26829cbf438794 / claude/project-thread-gz8gbn
- **Area / components under test:** node-typescript (unit test)
- **Machine:** cloud container

## What was tested and why

TypeScript node suite incl. shared-Ollama model filter test

## How it was run

npm test in the cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 268, failed 0, skipped 0 (packages); exit code 0; duration 12.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ff1d8c891af9` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_083243Z_node-typescript_ff1d8c8`
