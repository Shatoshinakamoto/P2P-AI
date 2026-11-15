# 2026-11-15_192745Z_nodes_bf80878 — Backend breaker in TypeScript, Rust, C++ nodes: rerun after the TypeScript test fix (Go, Python, TypeScript, Rust, docs)

- **Date (UTC) / duration:** 2026-11-15T19:27:45Z / 237.5 s
- **Requested by / task or thread:** thread: Close enterprise-release gaps (pushed by GPU thread)
- **Commit / branch / PR:** bf80878dcf1b82e95d0b0e080ae956c8192f2bd3 / claude/project-thread-ljozz5
- **Area / components under test:** nodes (unit test)
- **Machine:** cloud container

## What was tested and why

Rerun of 2026-11-15_192225Z_nodes_cf7ef4d after fixing the TypeScript breaker test that was cancelled on Linux because the event loop drained during pending fake lookups.

## How it was run

br-check.sh as in the previous run: Go node vet/test/race, Python node pytest, TypeScript npm ci + npm test, Rust cargo test --locked, docs checks. Gateway not changed. C++ not built in the cloud (proxy 403 on its GitHub download); covered by the PC C++ run in this PR (137/137).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 333, failed 0, skipped 5 (packages); exit code 0; duration 237.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash br-check.sh <repo>

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_192745Z_nodes_bf80878`
