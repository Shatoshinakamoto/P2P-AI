# 2026-11-15_182456Z_nodes_d2aebaa — Node job limits + backend breaker, rebased on main 090a28f: gateway, Go, Python, TypeScript, Rust suites and docs checks

- **Date (UTC) / duration:** 2026-11-15T18:24:56Z / 308.6 s
- **Requested by / task or thread:** thread: Close enterprise-release gaps (pushed by GPU thread)
- **Commit / branch / PR:** d2aebaaaed96784348bd19b567f4088aa920b968 / claude/project-thread-ljozz5
- **Area / components under test:** nodes (unit test)
- **Machine:** cloud container

## What was tested and why

Retest after rebasing the enterprise-gaps work (node job limits reported in capabilities and respected by the scheduler; backend circuit breaker in the Go and Python nodes) onto main after PR 493, before merging.

## How it was run

jl-check.sh: go vet + go test (gateway, Go node) with race on Limit/Latency/Scheduler/Breaker tests; Python node pytest in a venv with requirements.txt (pip-audit: no known vulnerabilities); TypeScript npm ci + npm test; Rust cargo test --locked; build_docs_bundle --check; check_api_docs. C++ not built in the cloud: its CMake FetchContent download of nlohmann/json from GitHub gets HTTP 403 from the proxy; the C++ change (2 files) is covered by PC run 2026-11-15_175453Z_node-cpp_8c66a44 (pass).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 330, failed 0, skipped 6 (packages); exit code 0; duration 308.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash jl-check.sh <repo> (in the run's command.txt)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_182456Z_nodes_d2aebaa`
