# 2026-11-15_032329Z_selftrain_fc9727a — Self-training batch st6b on the Windows PC: rerun of the st6 idle-lost misses after the timing fixes

- **Date (UTC) / duration:** 2026-11-15T03:23:29Z / not recorded
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** fc9727a9 / claude/project-thread-wray30
- **Area / components under test:** selftrain (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

The four selftrain_e2e.py idle-lost runs that missed on check timing in batch st6 (window: Go, Python, Rust; user_input: Python), with the script fixes of 6af7f1fe and 2b0d673d; user_input Go runs just before user_input Python, as in st6, to repeat the case where the previous run's mouse moves hold the next node at start.

## How it was run

D:\p2p-ai-ci\run-st6b.cmd on a fresh clone of bundle st6b-fc9727a9.bundle: mock drift check, then --expect-idle-lost window for go, python, rust and --expect-idle-lost user_input for go then python. Mock Ollama with MOCK_OLLAMA_HANG_S=40, loopback only, no Docker, no model. Start 03:23:29Z.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All five passed: window go 13/0, python 13/0, rust 13/0; user_input go 10/0, python 10/0. Mock drift check 9/9. Total 68 passed, 0 failed. Each eval was stopped with aborted / idle_lost and no score was stored.

passed 68, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Run D:\p2p-ai-ci\run-st6b.cmd from a clone of the branch at fc9727a9 on Windows with Go, Python 3.12 (cryptography) and Rust.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/st6b-clone.log`: log of the run
- `logs/st6b-done.txt`: log of the run
- `logs/st6b-e2e-input-go-gateway.log`: log of the run
- `logs/st6b-e2e-input-go-mock-ollama.log`: log of the run
- `logs/st6b-e2e-input-go-node.log`: log of the run
- `logs/st6b-e2e-input-go.log`: log of the run
- `logs/st6b-e2e-input-python-gateway.log`: log of the run
- `logs/st6b-e2e-input-python-mock-ollama.log`: log of the run
- `logs/st6b-e2e-input-python-node.log`: log of the run
- `logs/st6b-e2e-input-python.log`: log of the run
- `logs/st6b-e2e-window-go-gateway.log`: log of the run
- `logs/st6b-e2e-window-go-mock-ollama.log`: log of the run
- `logs/st6b-e2e-window-go-node.log`: log of the run
- `logs/st6b-e2e-window-go.log`: log of the run
- `logs/st6b-e2e-window-python-gateway.log`: log of the run
- `logs/st6b-e2e-window-python-mock-ollama.log`: log of the run
- `logs/st6b-e2e-window-python-node.log`: log of the run
- `logs/st6b-e2e-window-python.log`: log of the run
- `logs/st6b-e2e-window-rust-gateway.log`: log of the run
- `logs/st6b-e2e-window-rust-mock-ollama.log`: log of the run
- `logs/st6b-e2e-window-rust-node.log`: log of the run
- `logs/st6b-e2e-window-rust.log`: log of the run
- `logs/st6b-env.log`: log of the run
- `logs/st6b-hash.txt`: log of the run
- `logs/st6b-mock.log`: log of the run
- `logs/st6b-sha.txt`: log of the run
- `logs/st6b-start.txt`: log of the run
- `logs/st6b-ts-ci.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 5 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_032329Z_selftrain_fc9727a`
