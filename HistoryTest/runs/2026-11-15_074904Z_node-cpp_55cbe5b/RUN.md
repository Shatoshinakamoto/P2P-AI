# 2026-11-15_074904Z_node-cpp_55cbe5b — C++ node suite with instant pickup (MinGW g++ 16.2, Ninja)

- **Date (UTC) / duration:** 2026-11-15T07:49:04Z / 72.5 s
- **Requested by / task or thread:** Node routing: instant pickup and measured start latency (enterprise-release thread)
- **Commit / branch / PR:** 55cbe5b2189dfa6744a8aa47b2e53cc0618dc517 / local/instant-pickup
- **Area / components under test:** node-cpp (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

p2pnode_tests built from this commit with MinGW-w64 g++ 16.2.0 (cmake -G Ninja, Release); six tests added.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 72.5 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `55cbe5b2189d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_074904Z_node-cpp_55cbe5b`
