# 2026-12-07_111440Z_node-go_a3f6ff4 — Go node full suite with E10 swarm grant commands

- **Date (UTC) / duration:** 2026-12-07T11:14:40Z / 55.7 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** a3f6ff4670bb56b296320e2f505c8b1c9c9cef60 (plus uncommitted changes) / claude/project-thread-hkmdqq
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Go node module after adding nexus_swarm_grant/revoke and swarm runs

## How it was run

go test ./... in P2P-AI-Nodes/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 16, failed 0, skipped 7 (packages); exit code 0; duration 55.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `a3f6ff4670bb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_111440Z_node-go_a3f6ff4`
