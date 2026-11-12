# 2026-11-12_083308Z_node-cpp_ff1d8c8 — Nodes report only served models (C++)

- **Date (UTC) / duration:** 2026-11-12T08:33:08Z / 36.7 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** ff1d8c891af9564f1884e0c20c26829cbf438794 / claude/project-thread-gz8gbn
- **Area / components under test:** node-cpp (unit test)
- **Machine:** cloud container

## What was tested and why

C++ node suite incl. shared-Ollama model filter test

## How it was run

CMake build, then p2pnode_tests in the cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 36.7 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_083308Z_node-cpp_ff1d8c8`
