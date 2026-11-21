# 2026-11-21_154302Z_release_e5d8da1 — release.py + release_app.py unit tests: build caches in Docker volumes on Windows

- **Date (UTC) / duration:** 2026-11-21T15:43:02Z / 0.9 s
- **Requested by / task or thread:** thread: Move Rust builds off Windows drives in WSL
- **Commit / branch / PR:** e5d8da13a83614179b2292d7759141fbb9e97d31 / 603
- **Area / components under test:** release (unit test)
- **Machine:** cloud container

## What was tested and why

Unit tests of scripts/release.py (binaries: Go cache volume on Windows, tool_run volumes) and scripts/release_app.py (Linux build in Docker volumes) after moving build caches off Windows drives (WSL cargo performance warning).

## How it was run

python3 -m pytest -q scripts/test_release.py scripts/test_release_app.py (docker mocked; no Docker daemon in the cloud)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -m pytest -q scripts/test_release.py scripts/test_release_app.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_154302Z_release_e5d8da1`
