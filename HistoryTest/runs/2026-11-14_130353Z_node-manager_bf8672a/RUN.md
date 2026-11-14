# 2026-11-14_130353Z_node-manager_bf8672a — Node Manager control tests with refused-body draining

- **Date (UTC) / duration:** 2026-11-14T13:03:53Z / 14.0 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** bf8672ac70c2b3c87f95b88c734c85df07cc9cfb / claude/project-thread-zbymsc
- **Area / components under test:** node-manager (unit test)
- **Machine:** cloud container

## What was tested and why

tests/test_manager_control.py after early POST refusals read and drop a declared body of at most 64 KiB before answering (the Windows WinError 10053 fix). Linux does not reproduce the reset; the Windows check is for the PC

## How it was run

python3 -m pytest -q tests/test_manager_control.py in P2P-AI-Nodes/Python (cloud container, pytest installed for the run)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 14.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `bf8672ac70c2` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_130353Z_node-manager_bf8672a`
