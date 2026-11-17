# 2026-11-17_084055Z_node-manager_4e3786b — Node Manager tests after the deprecation notice

- **Date (UTC) / duration:** 2026-11-17T08:40:55Z / 11.4 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** 4e3786ba0f926b6863db7b9dcc2614630121bc24 / not recorded
- **Area / components under test:** node-manager (unit test)
- **Machine:** cloud container

## What was tested and why

p2pmanager unit tests after adding the deprecation notice (dashboard text, start-up warning)

## How it was run

pytest 8.4.2 in a scratch venv with P2P-AI-Nodes/Python/requirements.txt

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 11.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `4e3786ba0f92` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084055Z_node-manager_4e3786b`
