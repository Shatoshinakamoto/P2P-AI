# 2026-11-21_181638Z_nodes_0793bb1 — Node suites after merging main into #610 (activity list + master gate)

- **Date (UTC) / duration:** 2026-11-21T18:16:38Z / 269.3 s
- **Requested by / task or thread:** Housekeeper
- **Commit / branch / PR:** 0793bb127c66d4d7db3c64076ce48578b8aba250 (plus uncommitted changes) / #610 merge of main
- **Area / components under test:** nodes (unit test)
- **Machine:** cloud container

## What was tested and why

Merging main (ADR-032 master-origin gate) into #610 (activity list begin() before the gate) conflicted in node.cpp, node.py, node.rs and node.ts; resolved by keeping the activity begin() line and then main's combined public_network/master gate. Runs all four node suites.

## How it was run

pytest (Python), cargo test (Rust), npm test (TypeScript), p2pnode_tests (C++ built with pre-fetched deps)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 269.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `0793bb127c66` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_181638Z_nodes_0793bb1`
