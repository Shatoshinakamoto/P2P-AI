# 2026-12-04_002543Z_entrypoint_3ec25b6 — Node entrypoint tests incl. P2P_NODE_NEXUS_MAX_TOKENS

- **Date (UTC) / duration:** 2026-12-04T00:25:43Z / 5.7 s
- **Requested by / task or thread:** Pass 8 ADR-052
- **Commit / branch / PR:** 3ec25b64de57bc6be0f6c101c90839577ef9f829 / 658
- **Area / components under test:** entrypoint (unit test)
- **Machine:** cloud container

## What was tested and why

scripts/test_node_entrypoint.py (30 tests; new test_nexus_max_tokens: valid range written as a number, junk/out-of-range/injection refused, non-Go nodes refused).

## How it was run

python3 -I -m unittest discover -s scripts -p test_node_entrypoint.py -v

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 29, failed 0, skipped 1 (tests); exit code 0; duration 5.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `3ec25b64de57` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-04_002543Z_entrypoint_3ec25b6`
