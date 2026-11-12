# 2026-11-12_080546Z_node-typescript_1da970a — TypeScript node run inputs by reference

- **Date (UTC) / duration:** 2026-11-12T08:05:46Z / 12.0 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** 1da970a1004d9e187fdfcb0a7106227b430db342 / claude/project-thread-gz8gbn
- **Area / components under test:** node-typescript (unit test)
- **Machine:** cloud container

## What was tested and why

TypeScript node test suite incl. inputs_v1 download, checks, retries, refusals

## How it was run

npm test (tsc + node --test) in the cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 267, failed 0, skipped 0 (packages); exit code 0; duration 12.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `1da970a1004d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_080546Z_node-typescript_1da970a`
