# 2026-11-21_170021Z_node-cpp_46e91a7 — C++ node suite with the widened instant-pickup timing test

- **Date (UTC) / duration:** 2026-11-21T17:00:21Z / 46.6 s
- **Requested by / task or thread:** Claude (housekeeping thread)
- **Commit / branch / PR:** 46e91a7f25c2981a285c2dd73cb98e01f3c70df6 (plus uncommitted changes) / not recorded
- **Area / components under test:** node-cpp (unit test)
- **Machine:** cloud container

## What was tested and why

Whole C++ node test binary after widening run_asks_for_a_hold_and_skips_the_sleep (interval 1 s, hold 600 ms, bound 5 s); the old 0.2 s/150 ms/1.15 s bound failed on the loaded Windows PC on 2026-11-21

## How it was run

cmake Release build with FetchContent sources pre-fetched (same pinned versions, SHA-256 of httplib.h and monocypher tarball checked) because github archive downloads are refused in the cloud; then the p2pnode_tests binary

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 46.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cmake -S P2P-AI-Nodes/CPP -B build && cmake --build build && build/p2pnode_tests

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_170021Z_node-cpp_46e91a7`
