# 2026-11-12_054442Z_selftrain_cf21b57 — PC batch st4: self-training end to end of all five nodes on Windows after the fix

- **Date (UTC) / duration:** 2026-11-12T05:44:42Z / 374.0 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** cf21b57 / not recorded
- **Area / components under test:** selftrain (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/selftrain_e2e.py for the Go, Python, TypeScript, Rust and C++ nodes on Windows on commit cf21b57 (user-input rule relaxed for the test, node reasons printed on failure).

## How it was run

run-st4.cmd: npm ci (TypeScript), the C++ node from the st4 build, then selftrain_e2e.py --node X --keep per node; only the gateway, node and mock logs were copied (the mock logs are empty) and each work folder (throw-away keys) was deleted. No Docker; everything on 127.0.0.1.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All five nodes: 17 passed, 0 failed, 1 skipped each. The skip is the POSIX mode check of the score file (Windows guards files with ACLs).

passed 85, failed 0, skipped 5; duration 374.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

Every check passed for every node; st2 had failures for Go, Python and Rust.

## How to reproduce

git checkout cf21b57; on Windows: python scripts/selftrain_e2e.py --node go (and python, typescript, rust, cpp with --cpp-bin).

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/about.txt`: log of the run
- `logs/run-st4.cmd`: log of the run
- `logs/st4-e2e-cpp-gateway.log`: log of the run
- `logs/st4-e2e-cpp-node.log`: log of the run
- `logs/st4-e2e-cpp.log`: log of the run
- `logs/st4-e2e-go-gateway.log`: log of the run
- `logs/st4-e2e-go-node.log`: log of the run
- `logs/st4-e2e-go.log`: log of the run
- `logs/st4-e2e-python-gateway.log`: log of the run
- `logs/st4-e2e-python-node.log`: log of the run
- `logs/st4-e2e-python.log`: log of the run
- `logs/st4-e2e-rust-gateway.log`: log of the run
- `logs/st4-e2e-rust-node.log`: log of the run
- `logs/st4-e2e-rust.log`: log of the run
- `logs/st4-e2e-typescript-gateway.log`: log of the run
- `logs/st4-e2e-typescript-node.log`: log of the run
- `logs/st4-e2e-typescript.log`: log of the run
- `logs/st4-env.log`: log of the run
- `logs/st4-sha.txt`: log of the run
- `logs/st4-ts-ci.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 5 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_054442Z_selftrain_cf21b57`
