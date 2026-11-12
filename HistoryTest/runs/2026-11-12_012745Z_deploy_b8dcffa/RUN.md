# 2026-11-12_012745Z_deploy_b8dcffa — Node entrypoint self-training switch: deliberate faults

- **Date (UTC) / duration:** 2026-11-12T01:27:45Z / 16.9 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** b8dcffaaae343869a57606316f8e4633a18324c4 / not recorded
- **Area / components under test:** deploy (other test)
- **Machine:** cloud container

## What was tested and why

Whether scripts/test_node_entrypoint.py catches real faults in the new section: switch on by default, same start and end accepted, idle upper bound dropped, caps without the switch accepted, train kind written, nine windows allowed, any value read as true, minutes upper bound dropped, block not written.

## How it was run

entrypoint_mutate.py (in artifacts/) edits deploy/node-native-entrypoint.sh in place, runs the tests and restores the file, one fault at a time.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 16.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 entrypoint_mutate.py (from the repository root)

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/entrypoint_mutate.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_012745Z_deploy_b8dcffa`
