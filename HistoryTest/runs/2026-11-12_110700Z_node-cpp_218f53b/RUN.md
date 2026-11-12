# 2026-11-12_110700Z_node-cpp_218f53b — C++ node build and ctest on Windows (round rd12, MSYS2 mingw64)

- **Date (UTC) / duration:** 2026-11-12T11:07:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 218f53b / not recorded
- **Area / components under test:** node-cpp (build test)
- **Machine:** user PC (Windows)

## What was tested and why

cmake -G Ninja build (65 steps) and ctest of P2P-AI-Nodes/CPP on Windows; replaces the invalid rd10 run (no compiler). Covers inputs_v1 (#361) and the model filter (#367/#368) C++ tests.

## How it was run

MSYS2 mingw64 gcc/g++, CMake and Ninja from the host, pinned dependencies fetched by CMake.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T11:23:19Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

build-rc=0; ctest 1/1 p2pnode_tests passed (59.5 s), 100% passed.

passed 1, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

build and tests passed

## How to reproduce

Check out commit `218f53b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/cpp/rd12-cpp.log`: log of the run
- `logs/cpp/rd12-env.log`: log of the run
- `logs/cpp/rd12-tools.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_110700Z_node-cpp_218f53b`
