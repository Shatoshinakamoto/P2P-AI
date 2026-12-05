# 2026-12-05_150647Z_node-python_ee83d37 — pip-audit of pinned Python node requirements (AUD-P2P-09)

- **Date (UTC) / duration:** 2026-12-05T15:06:47Z / 7.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** ee83d37655a6e8250741a237c5d057500481dd2b (plus uncommitted changes) / not recorded
- **Area / components under test:** node-python (scan test)
- **Machine:** cloud container

## What was tested and why

pip-audit on P2P-AI-Nodes/Python/requirements.txt after exact pinning

## How it was run

pip-audit -r

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 7.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ee83d37655a6` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_150647Z_node-python_ee83d37`
