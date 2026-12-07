# 2026-12-07_081422Z_gateway_a98ce5c — Go gateway vet + tests with the codex-linux backend name

- **Date (UTC) / duration:** 2026-12-07T08:14:22Z / 155.9 s
- **Requested by / task or thread:** ADR-039 M11 thread
- **Commit / branch / PR:** a98ce5c168eefbfdeea98f2642f03b3cf340580b / claude/project-thread-bfm2wz
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Go gateway: codex-linux in the Linux backend allow-lists, record parsing, linux.backends mapping

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 155.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `a98ce5c168ee` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_081422Z_gateway_a98ce5c`
