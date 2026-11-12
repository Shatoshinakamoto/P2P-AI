# 2026-11-12_084025Z_node-cpp_60de805 — Served-models filter at source (C++)

- **Date (UTC) / duration:** 2026-11-12T08:40:25Z / 36.8 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** 60de805226a0194fe27f10ea80b4284b0236de3a / claude/project-thread-gz8gbn
- **Area / components under test:** node-cpp (unit test)
- **Machine:** cloud container

## What was tested and why

C++ node suite after moving the model filter into loaded()

## How it was run

CMake build, then p2pnode_tests in the cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 36.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `60de805226a0` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_084025Z_node-cpp_60de805`
