# 2026-11-15_184034Z_node-cpp_5e1e4cb — C++ node suite (MinGW g++ 16.2, Ninja) with the backend breaker

- **Date (UTC) / duration:** 2026-11-15T18:40:34Z / 71.7 s
- **Requested by / task or thread:** Backend breaker in the TypeScript, Rust and C++ nodes (enterprise-release thread)
- **Commit / branch / PR:** 5e1e4cb199eb936c3252f63cf1eafdd7c816add7 (plus uncommitted changes) / local/breaker-ts-rust-cpp
- **Area / components under test:** node-cpp (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

p2pnode_tests built from this commit, with three new tests: backend_breaker_fails_fast_and_recovers, backend_breaker_ignores_http_errors, run_inference_is_unavailable_while_the_backend_is_down.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 71.7 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_184034Z_node-cpp_5e1e4cb`
