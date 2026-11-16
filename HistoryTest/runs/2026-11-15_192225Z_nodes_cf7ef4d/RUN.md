# 2026-11-15_192225Z_nodes_cf7ef4d — Backend breaker in TypeScript, Rust, C++ nodes on main a8fa5b2: Go, Python, TypeScript, Rust suites and docs checks

- **Date (UTC) / duration:** 2026-11-15T19:22:25Z / 228.9 s
- **Requested by / task or thread:** thread: Close enterprise-release gaps (pushed by GPU thread)
- **Commit / branch / PR:** cf7ef4dd8ca22661d78a634b9a58a49ecf21ee5b / claude/project-thread-ljozz5
- **Area / components under test:** nodes (unit test)
- **Machine:** cloud container

## What was tested and why

Cloud retest before merging the enterprise-gaps bundle that adds the backend circuit breaker to the TypeScript, Rust and C++ nodes and keeps NODE-SPEC 10.1 address-policy refusals from opening it.

## How it was run

br-check.sh: go vet + go test (Go node) with race on Breaker/Limit/Policy tests; Python node pytest (venv with requirements.txt); TypeScript npm ci + npm test; Rust cargo test --locked; docs bundle and API docs checks. Gateway not changed, not rerun. C++ not built in the cloud: its CMake FetchContent download from GitHub gets HTTP 403 from the proxy; covered by the PC C++ run in this PR.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 329, failed 0, skipped 5 (packages); exit code 1; duration 228.9 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

bash br-check.sh <repo> (see command.txt)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_192225Z_nodes_cf7ef4d`
