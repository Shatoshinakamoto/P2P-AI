# 2026-11-12_010344Z_node-cpp_11ae2e5 — C++ node suite with idle-time self-training (S2b part 4)

- **Date (UTC) / duration:** 2026-11-12T01:03:44Z / 30.8 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 11ae2e5ecf55eab7f96f44166c445b7afeee9810 / not recorded
- **Area / components under test:** node-cpp (unit test)
- **Machine:** cloud container

## What was tested and why

The whole C++ node test suite after the self-training port: the 238 shared self_training cases (tests/selftrain.cpp, now read through a reference so every case is really checked), the node against the mock gateway and mock Ollama (eval_job refusals in order, preemption by real work, idle loss, own load, model unload, per-prompt deadline, endless backend, shutdown), the stoppable stream, and every older test.

## How it was run

Debug build with GCC and Ninja; the four dependencies (nlohmann/json 3.11.3, zlib 1.3.1, cpp-httplib 0.62.0, Monocypher 4.0.2) from local copies checked against the SHA-256 pins in CMakeLists.txt (FETCHCONTENT_SOURCE_DIR_*), because the cloud proxy refuses the GitHub archive downloads. GPU probe off (P2P_NODE_GPU_PROBE=0). The suite prints no machine-readable counts, so they are given by hand from its last line.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 118, failed 0, skipped 0; exit code 0; duration 30.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cmake -S P2P-AI-Nodes/CPP -B build -G Ninja && cmake --build build && P2P_NODE_GPU_PROBE=0 build/p2pnode_tests

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_010344Z_node-cpp_11ae2e5`
