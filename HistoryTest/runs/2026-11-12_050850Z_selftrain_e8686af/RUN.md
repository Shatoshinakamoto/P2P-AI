# 2026-11-12_050850Z_selftrain_e8686af — PC batch st3: Rust and C++ node tests on Windows with the hardware tool time limit

- **Date (UTC) / duration:** 2026-11-12T05:08:50Z / 171.0 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** e8686af / not recorded
- **Area / components under test:** selftrain (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

The Windows run of #347 (5 s limit and 1 MiB bound for hardware tools; C++ without a shell): Rust tests/tools.rs Windows cases and C++ tests/tool.cpp Windows cases (first run of the CreateProcessW branch).

## How it was run

run-st3.cmd: cargo test --locked in P2P-AI-Nodes/Rust; CMake + Ninja Release, then p2pnode_tests.exe with P2P_NODE_GPU_PROBE=0.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Rust: tools.rs 4 of 4 passed; integration 48 passed, 2 failed; all other binaries ok (rc=101). C++: build ok, 109 of 111 passed, all tool tests ok (rc=1).

passed not counted, failed not counted, skipped not counted; duration 171.0 s.

## Failures and analysis

The two failures in each node are the self-training stop fault also seen in st1 (self_training_per_task_deadline_ends_a_stalled_backend, self_training_running_eval_ends_on_shutdown_and_does_not_hold_it), not the tool time limit under test. Fixed in cf21b57, verified by batch st4.

## Verdict: partial

The tool time limit under test passed on Windows; the known self-training stop fault failed.

## How to reproduce

git checkout e8686af; on Windows: cargo test --locked (Rust), build and run p2pnode_tests.exe (C++).

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/st3-e8686af/about.txt`: log of the run
- `logs/st3-e8686af/run-st3.cmd`: log of the run
- `logs/st3-e8686af/st3-done.txt`: log of the run
- `logs/st3-e8686af/st3-env.log`: log of the run
- `logs/st3-e8686af/st3-hash.txt`: log of the run
- `logs/st3-e8686af/st3-node-cpp.log`: log of the run
- `logs/st3-e8686af/st3-node-rust.log`: log of the run
- `logs/st3-e8686af/st3-sha.txt`: log of the run
- `logs/st3-e8686af/st3-start.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_050850Z_selftrain_e8686af`
