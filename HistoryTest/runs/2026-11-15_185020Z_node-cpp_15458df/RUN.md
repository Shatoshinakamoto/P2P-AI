# 2026-11-15_185020Z_node-cpp_15458df — C++ node suite (MinGW g++ 16.2, Ninja) with the backend breaker

- **Date (UTC) / duration:** 2026-11-15T18:50:20Z / 61.4 s
- **Requested by / task or thread:** Backend breaker in the TypeScript, Rust and C++ nodes (enterprise-release thread)
- **Commit / branch / PR:** 15458df62f8f661b27b8b9b9039cb2f3c1c797b4 / local/breaker-ts-rust-cpp
- **Area / components under test:** node-cpp (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

p2pnode_tests built from this commit, with four new tests (backend_breaker_fails_fast_and_recovers, backend_breaker_ignores_http_errors, backend_breaker_ignores_policy_refusals, run_inference_is_unavailable_while_the_backend_is_down) and the fixed endless-stream mock.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 61.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `15458df62f8f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_185020Z_node-cpp_15458df`
