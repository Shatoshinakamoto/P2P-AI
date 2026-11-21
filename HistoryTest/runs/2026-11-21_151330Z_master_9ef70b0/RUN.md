# 2026-11-21_151330Z_master_9ef70b0 — ADR-032 phase 2: master opt-out switches on gateway, five nodes, setup and desktop

- **Date (UTC) / duration:** 2026-11-21T15:13:30Z / 8.0 s
- **Requested by / task or thread:** thread: Plan master gateway and STUN opt-out
- **Commit / branch / PR:** 9ef70b0be5de9ba855e179268cfe642d768132b6 (plus uncommitted changes) / 604
- **Area / components under test:** master (integration test)
- **Machine:** cloud container

## What was tested and why

Phase 2 of the master gateway (ADR-032, M1-M7 accepted): GATEWAY_MASTER on/off and the master origin in the Go gateway, serve_master in the Go, Python, TypeScript, Rust and C++ nodes, setup.sh --master, the options.json warns key and the desktop opt-out warning. Checks that off sends nothing to the master, nodes refuse master work when serve_master is false, and the gateway only sends master work to opted-in nodes.

## How it was run

The recorded command re-runs the quick suites (options check, setup/reach/entrypoint script tests, gateway master + schema tests, Go node master tests, desktop core cargo test, desktop app unit tests). The full suites ran in the same session on the same working tree and their logs are attached: Go gateway go vet + go test ./... (exit 0), Go node go test ./... (exit 0), Python node pytest (985 passed, 8 skipped), TypeScript node npm test (324 pass of 328, 4 skipped, 0 fail), Rust node cargo test integration (84 passed), C++ node p2pnode_tests (165/165), desktop app build + ui-smoke in headless Chromium (70 passed, 0 failed).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Quick suites: all passed (options 41 checked/0 problems; scripts 19+15+15 OK; desktop core 98 passed; app unit 19/19; gateway and Go node master tests ok). Full suites attached: all exit 0, no failures.

passed 1956, failed 0, skipped 12; exit code 0; duration 8.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash master-tests.sh <repo> (in artifacts/); plus: cd P2P-AI-Gateways/Go && go test ./...; cd P2P-AI-Nodes/Python && python -m pytest; cd P2P-AI-Nodes/TypeScript && npm test; cd P2P-AI-Nodes/Rust && cargo test; C++: cmake build then ./p2pnode_tests; cd P2P-AI-Desktop/app && npm run build && npm run ui-smoke

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/master-tests.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/app-build.log`: log of the run
- `logs/cpp-test.log`: log of the run
- `logs/gw-full.log`: log of the run
- `logs/nodego-full.log`: log of the run
- `logs/output.log`: log of the run
- `logs/py-full.log`: log of the run
- `logs/rust-node.log`: log of the run
- `logs/tsnode-test.log`: log of the run
- `logs/ui-smoke.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_151330Z_master_9ef70b0`
