# 2026-11-12_044744Z_selftrain_a0f953a — PC batch st1: Windows unit tests of all five nodes and the Go gateway, and the old end to end

- **Date (UTC) / duration:** 2026-11-12T04:47:44Z / 510.0 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** a0f953a / not recorded
- **Area / components under test:** selftrain (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

First Windows run of ADR-023 slice S2b: unit tests of the Go, Python, TypeScript, Rust and C++ nodes and the Go gateway, the C++ build with its four SHA-256-pinned downloads, and scripts/selftrain_e2e.py as it was at a0f953a (before the Windows fix #345).

## How it was run

run-st1.cmd on the maintainer's Windows PC, no Docker: go test ./... (node, gateway), pytest -q tests in a venv (cryptography, pytest), npm ci + npm test, cargo test --locked, CMake + Ninja Release + p2pnode_tests.exe, then selftrain_e2e.py --node X for the five nodes. Go 1.27.3, Python 3.12.0, Node.js 24.21.0, Rust 1.99.1, CMake 4.4.4, MinGW-w64 g++.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Go node: ok (rc=0). Go gateway: ok (rc=0). TypeScript node: ok (rc=0). Python node: 755 passed, 5 failed, 20 skipped. Rust node: integration 48 passed, 2 failed (all other test binaries ok). C++ node: build ok, 109 of 111 tests passed. End to end, all five nodes: rc=2, timed out after 20 s waiting for the mock Ollama.

passed not counted, failed not counted, skipped not counted; duration 510.0 s.

## Failures and analysis

Product fault (Windows only): a running eval did not stop at its per-prompt deadline or on shutdown in the Python, Rust and C++ nodes (Python test_eval_job_task_deadline, test_eval_job_ends_on_shutdown, test_abortable_stream_abort_while_the_backend_is_silent; Rust and C++ self_training_per_task_deadline_ends_a_stalled_backend and self_training_running_eval_ends_on_shutdown_and_does_not_hold_it): a socket shutdown does not wake a blocked read on Windows. Python also: test_abortable_stream_abort_between_lines raised WinError 10053 after the abort, and test_eval_job_runs_and_returns_answers booked 0 minutes (time.monotonic moves in 15.6 ms steps on Windows before Python 3.13). End to end: the expected fault of the old script (children without SYSTEMROOT), fixed by #345 before this batch ran. All fixed in commit cf21b57, verified by batch st4.

## Verdict: fail

Real Windows faults in three nodes (fixed later); the end to end used the old script.

## How to reproduce

git checkout a0f953a; on Windows run the commands of run-st1.cmd (logs/run-st1.cmd).

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/st1-a0f953a/about.txt`: log of the run
- `logs/st1-a0f953a/run-st1.cmd`: log of the run
- `logs/st1-a0f953a/st1-clone.log`: log of the run
- `logs/st1-a0f953a/st1-done.txt`: log of the run
- `logs/st1-a0f953a/st1-e2e-cpp.log`: log of the run
- `logs/st1-a0f953a/st1-e2e-go.log`: log of the run
- `logs/st1-a0f953a/st1-e2e-python.log`: log of the run
- `logs/st1-a0f953a/st1-e2e-rust.log`: log of the run
- `logs/st1-a0f953a/st1-e2e-typescript.log`: log of the run
- `logs/st1-a0f953a/st1-env.log`: log of the run
- `logs/st1-a0f953a/st1-gw-go.log`: log of the run
- `logs/st1-a0f953a/st1-hash.txt`: log of the run
- `logs/st1-a0f953a/st1-node-cpp.log`: log of the run
- `logs/st1-a0f953a/st1-node-go-st.log`: log of the run
- `logs/st1-a0f953a/st1-node-go.log`: log of the run
- `logs/st1-a0f953a/st1-node-python.log`: log of the run
- `logs/st1-a0f953a/st1-node-rust.log`: log of the run
- `logs/st1-a0f953a/st1-node-ts.log`: log of the run
- `logs/st1-a0f953a/st1-sha.txt`: log of the run
- `logs/st1-a0f953a/st1-start.txt`: log of the run
- `logs/st1-a0f953a/st1-venv.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 3 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_044744Z_selftrain_a0f953a`
