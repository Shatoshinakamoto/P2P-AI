# 2026-12-07_081658Z_node-go_a98ce5c — Go node vet + tests with the codex-linux runner backend

- **Date (UTC) / duration:** 2026-12-07T08:16:58Z / 45.9 s
- **Requested by / task or thread:** ADR-039 M11 thread
- **Commit / branch / PR:** a98ce5c168eefbfdeea98f2642f03b3cf340580b / claude/project-thread-bfm2wz
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Go node: p2psandbox codex-linux backend, helper path checks, argv building (real-helper tests skip here; see the codexbox-linux e2e run)

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 13, failed 0, skipped 8 (packages); exit code 0; duration 45.9 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_081658Z_node-go_a98ce5c`
