# 2026-12-07_091125Z_node-go_9fc70df — NR-7 node: full Go node suite with the dual-engine slot split

- **Date (UTC) / duration:** 2026-12-07T09:11:25Z / 54.1 s
- **Requested by / task or thread:** W1 NEXUS runtime thread (NR-7)
- **Commit / branch / PR:** 9fc70df3428c0f12b3bcc2ad844d077cfa5e0699 / claude/project-thread-hkmdqq
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Full Go node suite after NR-7: SplitSlots optimiser (even split, hybrid kv, demand shift with a one-slot floor, job and class caps, one-slot memory, no memory, hostile caps), slotGate enforcement incl. a 0-slot engine, strict engine_demand parsing, slot_split config validation, a dual-engine node advertising slots and refusing a native job over its split; plus every existing test.

## How it was run

cd P2P-AI-Nodes/Go && go vet ./... && go test ./... -count=1 (cloud container).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 16, failed 0, skipped 7 (packages); exit code 0; duration 54.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9fc70df3428c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_091125Z_node-go_9fc70df`
