# 2026-11-12_075848Z_node-python_32d1841 — Python node run inputs by reference

- **Date (UTC) / duration:** 2026-11-12T07:58:48Z / 104.0 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** 32d18415f99f0108100e45ef76a5059847501b9e / claude/project-thread-gz8gbn
- **Area / components under test:** node-python (unit test)
- **Machine:** cloud container

## What was tested and why

Python node test suite incl. inputs_v1 download, checks, retries, refusals

## How it was run

pytest on the Python node tests in the cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 104.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `32d18415f99f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_075848Z_node-python_32d1841`
