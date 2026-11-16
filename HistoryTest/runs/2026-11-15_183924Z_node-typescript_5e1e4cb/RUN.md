# 2026-11-15_183924Z_node-typescript_5e1e4cb — TypeScript node suite (Node v24.21.0) with the backend breaker

- **Date (UTC) / duration:** 2026-11-15T18:39:24Z / 25.4 s
- **Requested by / task or thread:** Backend breaker in the TypeScript, Rust and C++ nodes (enterprise-release thread)
- **Commit / branch / PR:** 5e1e4cb199eb936c3252f63cf1eafdd7c816add7 / local/breaker-ts-rust-cpp
- **Area / components under test:** node-typescript (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

npm test (tsc build and every node:test file) on this commit, with the new test/backend_breaker.test.ts (5 tests).

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 25.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `5e1e4cb199eb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_183924Z_node-typescript_5e1e4cb`
