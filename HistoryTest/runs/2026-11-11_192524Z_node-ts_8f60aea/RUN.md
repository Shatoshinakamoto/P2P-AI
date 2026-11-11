# 2026-11-11_192524Z_node-ts_8f60aea — TypeScript node tests: reputation in auto re-selection

- **Date (UTC) / duration:** 2026-11-11T19:25:24Z / 6.1 s
- **Requested by / task or thread:** Decentralized-discovery-thread
- **Commit / branch / PR:** 8f60aea4e32a28997f5281447b9bbc156348da53 / claude/project-thread-placvl
- **Area / components under test:** node-ts (unit test)
- **Machine:** cloud container

## What was tested and why

Auto re-selection reputation rule (switch only to gateways that answered the last 2 rounds and failed none of the last 4), TypeScript node, all test files

## How it was run

npm test in P2P-AI-Nodes/TypeScript; cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 222, failed 0, skipped 0 (packages); exit code 0; duration 6.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `8f60aea4e32a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_192524Z_node-ts_8f60aea`
