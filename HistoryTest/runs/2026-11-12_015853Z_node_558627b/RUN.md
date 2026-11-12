# 2026-11-12_015853Z_node_558627b — Rust and C++ hardware tool runners: deliberate faults

- **Date (UTC) / duration:** 2026-11-12T01:58:53Z / 788.2 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 558627bd90fbb90bc563f90f01bd1e2af36af185 / not recorded
- **Area / components under test:** node (other test)
- **Machine:** cloud container

## What was tested and why

Twelve deliberate faults in the new bounded tool runners (Rust run_tool_within, C++ run_tool): no time limit, longer limit, no output bound, no drain after the bound, output of a failed or slow run kept, waiting forever on a held pipe, no grace for a held pipe, a shell in place of the argument list. Each must make the tool tests fail or hang.

## How it was run

scratchpad tool_mutate.py: edits one line, rebuilds, runs only tests/tools.rs (Rust) or p2pnode_tests (C++), restores the file; cloud runner (Linux). The script is kept in artifacts/.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 788.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `558627bd90fb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/tool_mutate.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_015853Z_node_558627b`
