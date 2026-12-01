# 2026-12-01_070415Z_entrypoint_04ba90c — E1a node entrypoint tests incl. ModelEngine

- **Date (UTC) / duration:** 2026-12-01T07:04:15Z / 4.1 s
- **Requested by / task or thread:** Nexus runtime thread, ADR-038 E1a
- **Commit / branch / PR:** 04ba90c1e89d2d7326a2bfeecf4474e66298d24a / claude/project-thread-o4myjw
- **Area / components under test:** entrypoint (unit test)
- **Machine:** cloud container

## What was tested and why

deploy/node-native-entrypoint.sh tests, new ModelEngine class: allow-listed engine, URL shape, token only as a readable absolute file path, Go node only.

## How it was run

python3 -I scripts/test_node_entrypoint.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 28, failed 0, skipped 1 (tests); exit code 0; duration 4.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/test_node_entrypoint.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_070415Z_entrypoint_04ba90c`
