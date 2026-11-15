# 2026-11-15_175453Z_node-cpp_8c66a44 — C++ node suite (MinGW g++ 16.2, Ninja)

- **Date (UTC) / duration:** 2026-11-15T17:54:53Z / 75.8 s
- **Requested by / task or thread:** Node job limits in capabilities and the scheduler (enterprise-release thread)
- **Commit / branch / PR:** 8c66a441c937595f97eff9db7765fb29710fed27 / local/node-job-limits
- **Area / components under test:** node-cpp (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

p2pnode_tests built from this commit, with the job limits in capabilities (one new test).

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 75.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `8c66a441c937` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_175453Z_node-cpp_8c66a44`
