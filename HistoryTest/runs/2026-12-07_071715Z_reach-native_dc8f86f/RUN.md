# 2026-12-07_071715Z_reach-native_dc8f86f — Native reach (ADR-026 phase 6): Go node + gateway suites, desktop builtin tests

- **Date (UTC) / duration:** 2026-12-07T07:17:15Z / 196.9 s
- **Requested by / task or thread:** W5 thread: extend network reach without port forwarding
- **Commit / branch / PR:** dc8f86f8dc7f4ff383d45adb3ba49086db5c067e / claude/project-thread-1k8n99
- **Area / components under test:** reach-native (integration test)
- **Machine:** cloud container

## What was tested and why

ADR-026 phase 6: the reach agent linked into the Go node (node.json reach, discovery probe/auto-join through advert relays) and Go gateway (GATEWAY_REACH_SERVE), plus the desktop Built-in engine writing node.json reach for relayed join files. New end-to-end tests run a real relay and tunnel on loopback.

## How it was run

bash run.sh <repo> (artifacts/run.sh): go vet + go test ./... in P2P-AI-Nodes/Go and P2P-AI-Gateways/Go (Go 1.27.4), verbose runs of the new tests, cargo fmt --check + cargo test --lib builtin in P2P-AI-Desktop/core, gofmt on changed files.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 0 (tests); exit code 0; duration 196.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash HistoryTest/runs/<this run>/artifacts/run.sh .

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/run.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_071715Z_reach-native_dc8f86f`
