# 2026-11-14_133705Z_node-python_9f40706 — Python node suite after the mock thread fix

- **Date (UTC) / duration:** 2026-11-14T13:37:05Z / 142.3 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 9f4070675cfd5afceddef24db4b3362799b7197b / claude/project-thread-zbymsc
- **Area / components under test:** node-python (unit test)
- **Machine:** cloud container

## What was tested and why

Full Python node test suite after tests/mocks.py waits on an event that close() sets (exit crash in PC rd47)

## How it was run

python3 -m pytest -q tests

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 142.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9f4070675cfd` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_133705Z_node-python_9f40706`
