# 2026-11-14_131444Z_node-manager_72f01ce — Node Manager control tests, oversize POST headers only

- **Date (UTC) / duration:** 2026-11-14T13:14:44Z / 15.0 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 72f01ce1223928f190f6742bd28376fcb6c7a14a / claude/project-thread-zbymsc
- **Area / components under test:** node-manager (unit test)
- **Machine:** cloud container

## What was tested and why

tests/test_manager_control.py after the 413 test sends headers only (PR 474, PC rd46 reset)

## How it was run

python3 -m pytest -q tests/test_manager_control.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 15.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `72f01ce12239` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_131444Z_node-manager_72f01ce`
