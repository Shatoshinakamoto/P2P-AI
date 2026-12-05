# 2026-12-05_195923Z_node-cpp_50c0b20 — NR-9: C++ node advertises engines

- **Date (UTC) / duration:** 2026-12-05T19:59:23Z / 0.9 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 50c0b2013ebfe01cccb42f8acf037ff620b7e674 / not recorded
- **Area / components under test:** node-cpp (unit test)
- **Machine:** cloud container

## What was tested and why

C++ node full test binary incl. the new engines assertion

## How it was run

cmake build of p2pnode_tests in a temp dir, then run it

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 0.9 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

cmake -S P2P-AI-Nodes/CPP -B build && cmake --build build -j && build/p2pnode_tests

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_195923Z_node-cpp_50c0b20`
