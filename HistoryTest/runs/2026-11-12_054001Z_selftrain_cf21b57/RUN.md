# 2026-11-12_054001Z_selftrain_cf21b57 — PC batch st4: Python, Rust and C++ node tests on Windows after the Windows stop fix

- **Date (UTC) / duration:** 2026-11-12T05:40:01Z / 400.0 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** cf21b57 / not recorded
- **Area / components under test:** selftrain (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

The Windows check of commit cf21b57, which fixes what batches st1 and st3 found: a running eval did not stop at its deadline or on shutdown in the Python, Rust and C++ nodes, and the Python node booked no time for a short eval.

## How it was run

run-st4.cmd on the maintainer's Windows PC, no Docker: pytest -q tests (Python node, venv with cryptography and pytest), cargo test --locked (Rust node), CMake + Ninja Release with the four SHA-256-pinned downloads and p2pnode_tests.exe with P2P_NODE_GPU_PROBE=0 (C++ node). Python 3.12.0, Rust 1.99.1, CMake 4.4.4, MinGW-w64 g++.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Python node: 762 passed, 20 skipped, 0 failed (the five tests that failed in st1 pass). Rust node: 139 passed, 0 failed, integration 50 of 50 (48 of 50 in st1 and st3). C++ node: build ok, 112 of 112 passed (109 of 111 in st1 and st3; one test is new).

passed 1013, failed 0, skipped 20; duration 400.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

Every test of the three nodes passed on Windows, including the ones that failed in st1 and st3.

## How to reproduce

git checkout cf21b57 (or the merge of this PR); on Windows run the unit test part of run-st4.cmd (logs/run-st4.cmd).

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/about.txt`: log of the run
- `logs/run-st4.cmd`: log of the run
- `logs/st4-clone.log`: log of the run
- `logs/st4-done.txt`: log of the run
- `logs/st4-env.log`: log of the run
- `logs/st4-hash.txt`: log of the run
- `logs/st4-node-cpp.log`: log of the run
- `logs/st4-node-python.log`: log of the run
- `logs/st4-node-rust.log`: log of the run
- `logs/st4-sha.txt`: log of the run
- `logs/st4-start.txt`: log of the run
- `logs/st4-venv.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_054001Z_selftrain_cf21b57`
