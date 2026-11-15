# 2026-11-15_025447Z_selftrain_8eac299 — Self-training batch st6 on the Windows PC: an eval stops when idle is lost (all five nodes)

- **Date (UTC) / duration:** 2026-11-15T02:54:47Z / 1176.0 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 8eac299e / claude/project-thread-wray30
- **Area / components under test:** selftrain (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

The open self-training check: an idle condition that turns false while an eval runs must stop it. selftrain_e2e.py --expect-idle-lost window for the Go, Python, TypeScript, Rust and C++ nodes (the node's time window closes mid-eval), and --expect-idle-lost user_input for the Go and Python nodes (a zero-pixel mouse move through the Windows API mid-eval).

## How it was run

D:\p2p-ai-ci\run-st6.cmd on a fresh clone of bundle st6-8eac299e.bundle: npm ci for the TypeScript node, CMake + Ninja build of the C++ node (run with --cpp-bin), mock drift check, then the seven runs one after another. Mock Ollama with MOCK_OLLAMA_HANG_S=40, loopback only, no Docker, no model. Start 02:54:47Z, done 03:14:23Z.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Every node stopped the eval with idle_lost: in all seven runs the gateway counted 1 sent, 1 aborted, 0 completed, stored no score, fewer than 8 generations started, and the node log says aborted / idle_lost (window: after 113 to 131 s; user_input: about 4 s after the mouse move). Counts: window go 12/1, python 12/1, typescript 13/0, rust 12/1, cpp 13/0; user_input go 10/0, python 9/1; mock drift check 9/9. Total 90 passed, 4 failed.

passed 90, failed 4, skipped not counted; duration 1176.0 s.

## Failures and analysis

All four are check timing in the script, not node faults: (1) window go: the Go node answered its first status only after about a minute, past the 55 s wait; (2, 3) window python and rust: right after the abort the node listed only idle_work, the outside_windows reason a moment later; (4) user_input python: the run started 8 s after the Go run's mouse moves, so the first status said user_input instead of settling. Fixed in 6af7f1fe and 2b0d673d; rerun as batch st6b.

## Verdict: partial

No reason recorded.

## How to reproduce

Run D:\p2p-ai-ci\run-st6.cmd from a clone of the branch at 8eac299e on Windows with Go, Node, Python 3.12 (cryptography), Rust, CMake, Ninja and MinGW g++.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/st6-clone.log`: log of the run
- `logs/st6-done.txt`: log of the run
- `logs/st6-e2e-input-go-gateway.log`: log of the run
- `logs/st6-e2e-input-go-mock-ollama.log`: log of the run
- `logs/st6-e2e-input-go-node.log`: log of the run
- `logs/st6-e2e-input-go.log`: log of the run
- `logs/st6-e2e-input-python-gateway.log`: log of the run
- `logs/st6-e2e-input-python-mock-ollama.log`: log of the run
- `logs/st6-e2e-input-python-node.log`: log of the run
- `logs/st6-e2e-input-python.log`: log of the run
- `logs/st6-e2e-window-cpp-gateway.log`: log of the run
- `logs/st6-e2e-window-cpp-mock-ollama.log`: log of the run
- `logs/st6-e2e-window-cpp-node.log`: log of the run
- `logs/st6-e2e-window-cpp.log`: log of the run
- `logs/st6-e2e-window-go-gateway.log`: log of the run
- `logs/st6-e2e-window-go-mock-ollama.log`: log of the run
- `logs/st6-e2e-window-go-node.log`: log of the run
- `logs/st6-e2e-window-go.log`: log of the run
- `logs/st6-e2e-window-python-gateway.log`: log of the run
- `logs/st6-e2e-window-python-mock-ollama.log`: log of the run
- `logs/st6-e2e-window-python-node.log`: log of the run
- `logs/st6-e2e-window-python.log`: log of the run
- `logs/st6-e2e-window-rust-gateway.log`: log of the run
- `logs/st6-e2e-window-rust-mock-ollama.log`: log of the run
- `logs/st6-e2e-window-rust-node.log`: log of the run
- `logs/st6-e2e-window-rust.log`: log of the run
- `logs/st6-e2e-window-typescript-gateway.log`: log of the run
- `logs/st6-e2e-window-typescript-mock-ollama.log`: log of the run
- `logs/st6-e2e-window-typescript-node.log`: log of the run
- `logs/st6-e2e-window-typescript.log`: log of the run
- `logs/st6-env.log`: log of the run
- `logs/st6-hash.txt`: log of the run
- `logs/st6-mock.log`: log of the run
- `logs/st6-node-cpp.log`: log of the run
- `logs/st6-sha.txt`: log of the run
- `logs/st6-start.txt`: log of the run
- `logs/st6-ts-ci.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 7 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_025447Z_selftrain_8eac299`
