# 2026-11-12_082013Z_node-cpp_0fae602 — C++ node run inputs by reference

- **Date (UTC) / duration:** 2026-11-12T08:20:13Z / 36.7 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** 0fae602161c42f0e7bc0c9803454c9179d8dd103 / claude/project-thread-gz8gbn
- **Area / components under test:** node-cpp (unit test)
- **Machine:** cloud container

## What was tested and why

C++ node test suite incl. inputs_v1 download, checks, retries, refusals

## How it was run

CMake build of P2P-AI-Nodes/CPP, then p2pnode_tests in the cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 36.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `0fae602161c4` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_082013Z_node-cpp_0fae602`
