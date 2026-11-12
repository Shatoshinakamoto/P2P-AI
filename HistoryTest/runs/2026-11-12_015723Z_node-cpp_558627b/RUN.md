# 2026-11-12_015723Z_node-cpp_558627b — C++ node: all tests after the hardware tool time limit

- **Date (UTC) / duration:** 2026-11-12T01:57:23Z / 37.8 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 558627bd90fbb90bc563f90f01bd1e2af36af185 / not recorded
- **Area / components under test:** node-cpp (unit test)
- **Machine:** cloud container

## What was tested and why

The C++ node's test binary after run_tool (src/tool.cpp) replaced popen: 129 tests, 11 of them new in tests/tool.cpp (time limit, output bound, no shell, held pipe, GPU probe against a hanging stand-in nvidia-smi).

## How it was run

cmake --build of the existing Release build tree (dependencies from local copies checked against the SHA-256 pins), then p2pnode_tests with P2P_NODE_GPU_PROBE=0, cloud runner (Linux).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 129, failed 0, skipped not counted; exit code 0; duration 37.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `558627bd90fb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_015723Z_node-cpp_558627b`
