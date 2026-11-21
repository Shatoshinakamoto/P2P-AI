# 2026-11-21_121135Z_release-app_15441e7 — release_app.py unit tests: Linux build keeps cargo in Docker volumes

- **Date (UTC) / duration:** 2026-11-21T12:11:35Z / 0.6 s
- **Requested by / task or thread:** thread: Move Rust builds off Windows drives in WSL
- **Commit / branch / PR:** 15441e7ce1a0f7433c19be678b0f6fbf4d7ffd49 / claude/project-thread-0fo2r5
- **Area / components under test:** release-app (unit test)
- **Machine:** cloud container

## What was tested and why

Unit tests of scripts/release_app.py after moving the Linux installer build's source, target/ and crate cache from host bind mounts to Docker volumes (WSL cargo performance warning on the release PC). New tests check the mounts, unique per-build volume names, volume removal and the --cache-dir bind fallback.

## How it was run

python3 -m pytest -q scripts/test_release_app.py (docker and git mocked; the cloud machine has no Docker daemon)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -m pytest -q scripts/test_release_app.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_121135Z_release-app_15441e7`
