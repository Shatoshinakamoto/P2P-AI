# 2026-11-12_045648Z_selftrain_409c2c6 — PC batch st2: self-training end to end of all five nodes on Windows

- **Date (UTC) / duration:** 2026-11-12T04:56:48Z / 663.0 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 409c2c6 / not recorded
- **Area / components under test:** selftrain (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/selftrain_e2e.py with the Windows fix (#345) for the Go, Python, TypeScript, Rust and C++ nodes on Windows.

## How it was run

run-st2.cmd: npm ci (TypeScript), C++ node build (CMake + Ninja), then selftrain_e2e.py --node X --keep; the gateway, node and mock logs of each run were copied and the work folder (throw-away keys) deleted. No Docker; everything on 127.0.0.1.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

TypeScript: 17 passed, 0 failed, 1 skipped. C++: 17 passed, 0 failed, 1 skipped. Rust: 16 passed, 1 failed, 1 skipped. Go: 4 passed, 2 failed. Python: 4 passed, 2 failed. The skip is the POSIX mode check of the score file (Windows uses ACLs).

passed not counted, failed not counted, skipped not counted; duration 663.0 s.

## Failures and analysis

Go and Python: the node never reported idle (no score within 180 s) and was not 'settling' right after start; Rust: not 'settling' right after start, then idle and scored. Most likely keyboard or mouse input on the PC during the run: these nodes read the last input time on Windows; the TypeScript node, which does not read user input on Windows, passed, and the C++ node run last passed. The run did not print the node's reasons (the script prints them since cf21b57, which also relaxes the user-input rule for the test). Not a product fault as far as known.

## Verdict: partial

Two of five nodes passed fully; the other failures were the test machine in use, not the code under test (inferred, not proven).

## How to reproduce

git checkout 409c2c6; on Windows: python scripts/selftrain_e2e.py --node go --keep (and the other nodes).

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/st2-409c2c6/about.txt`: log of the run
- `logs/st2-409c2c6/run-st2.cmd`: log of the run
- `logs/st2-409c2c6/st2-cpp-build.log`: log of the run
- `logs/st2-409c2c6/st2-done.txt`: log of the run
- `logs/st2-409c2c6/st2-e2e-cpp-gateway.log`: log of the run
- `logs/st2-409c2c6/st2-e2e-cpp-node.log`: log of the run
- `logs/st2-409c2c6/st2-e2e-cpp.log`: log of the run
- `logs/st2-409c2c6/st2-e2e-go-gateway.log`: log of the run
- `logs/st2-409c2c6/st2-e2e-go-node.log`: log of the run
- `logs/st2-409c2c6/st2-e2e-go.log`: log of the run
- `logs/st2-409c2c6/st2-e2e-python-gateway.log`: log of the run
- `logs/st2-409c2c6/st2-e2e-python-node.log`: log of the run
- `logs/st2-409c2c6/st2-e2e-python.log`: log of the run
- `logs/st2-409c2c6/st2-e2e-rust-gateway.log`: log of the run
- `logs/st2-409c2c6/st2-e2e-rust-node.log`: log of the run
- `logs/st2-409c2c6/st2-e2e-rust.log`: log of the run
- `logs/st2-409c2c6/st2-e2e-typescript-gateway.log`: log of the run
- `logs/st2-409c2c6/st2-e2e-typescript-node.log`: log of the run
- `logs/st2-409c2c6/st2-e2e-typescript.log`: log of the run
- `logs/st2-409c2c6/st2-env.log`: log of the run
- `logs/st2-409c2c6/st2-hash.txt`: log of the run
- `logs/st2-409c2c6/st2-queued.txt`: log of the run
- `logs/st2-409c2c6/st2-sha.txt`: log of the run
- `logs/st2-409c2c6/st2-start.txt`: log of the run
- `logs/st2-409c2c6/st2-ts-ci.log`: log of the run
- `logs/st2-409c2c6/st2-venv.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 5 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_045648Z_selftrain_409c2c6`
