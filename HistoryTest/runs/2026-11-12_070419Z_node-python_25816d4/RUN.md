# 2026-11-12_070419Z_node-python_25816d4 — pip-audit of the build requirements with macOS entries

- **Date (UTC) / duration:** 2026-11-12T07:04:19Z / 0.5 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** 25816d4b195779b9d74c950cd1d519980de0b211 / claude/project-thread-gz8gbn
- **Area / components under test:** node-python (scan test)
- **Machine:** cloud container

## What was tested and why

known vulnerabilities in requirements-build.txt incl. macholib and pyobjc

## How it was run

pip-audit 2.10.1 --disable-pip --no-deps -r

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `25816d4b1957` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_070419Z_node-python_25816d4`
