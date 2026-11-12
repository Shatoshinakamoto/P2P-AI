# 2026-11-12_054359Z_node_cf21b57 — Windows stop fix: deliberate faults (Python and C++)

- **Date (UTC) / duration:** 2026-11-12T05:43:59Z / 45.4 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** cf21b572a9a074a38b7c36bc9770cfb8c05e1e3d / not recorded
- **Area / components under test:** node (other test)
- **Machine:** cloud container

## What was tested and why

Each fault undoes one part of the fix; a test must fail for each. The Rust fault (timeout set through a cloned handle) cannot be seen on Linux and is covered by PC batch st4.

## How it was run

wst_mutate.py: one fault at a time in the source, the matching test run, the file restored.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 45.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `cf21b572a9a0` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_054359Z_node_cf21b57`
