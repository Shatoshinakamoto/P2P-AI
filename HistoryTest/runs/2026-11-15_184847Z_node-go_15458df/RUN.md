# 2026-11-15_184847Z_node-go_15458df — Go node suite (go1.27.3) with the policy-refusal change

- **Date (UTC) / duration:** 2026-11-15T18:48:47Z / 34.1 s
- **Requested by / task or thread:** Backend breaker in the TypeScript, Rust and C++ nodes (enterprise-release thread)
- **Commit / branch / PR:** 15458df62f8f661b27b8b9b9039cb2f3c1c797b4 / local/breaker-ts-rust-cpp
- **Area / components under test:** node-go (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

go test ./... on this commit: the Go node no longer opens its backend breaker on an address-policy refusal (new TestBackendBreakerIgnoresPolicyRefusals).

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 7, failed 0, skipped 3 (packages); exit code 0; duration 34.1 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_184847Z_node-go_15458df`
