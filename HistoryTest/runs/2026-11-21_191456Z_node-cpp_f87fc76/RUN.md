# 2026-11-21_191456Z_node-cpp_f87fc76 — C++ node tests after the vectors() lifetime fix

- **Date (UTC) / duration:** 2026-11-21T19:14:56Z / 46.4 s
- **Requested by / task or thread:** Check roadmap status for all three projects
- **Commit / branch / PR:** f87fc764cc11ced305301c629e640b946cb270e4 / not recorded
- **Area / components under test:** node-cpp (unit test)
- **Machine:** cloud container

## What was tested and why

p2pnode_tests (all C++ node unit and integration tests) after unit.cpp's vectors() returns a reference to one parsed copy

## How it was run

cmake build with local FetchContent sources, then ctest --output-on-failure

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 46.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `f87fc764cc11` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_191456Z_node-cpp_f87fc76`
