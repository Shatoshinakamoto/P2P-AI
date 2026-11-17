# 2026-11-17_051606Z_desktop_6511d9c — Desktop app: federation controls (admin port step 3), core + shell + app + UI smoke

- **Date (UTC) / duration:** 2026-11-17T05:16:06Z / 73.0 s
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 6511d9c4f14f3901d79aedc8a056e56c05d89746 / claude/project-thread-1y6zcp
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

federation.rs input checks (cluster names, labels, token ids, levels never private), list parsing (bounded, cleaned, fail closed), token file text; fmt and clippy of core and the Tauri shell (now buildable in the cloud with webkit2gtk installed), all core tests, app unit tests, type check, build and UI smoke with the new Federation check (Cancel changes nothing; approve, move, make cluster, token file, leave; a cluster label with markup stays text).

## How it was run

set -e chain from the repository root.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 73.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Run command.txt from the repository root (Linux needs libwebkit2gtk-4.1-dev for the shell step).

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_051606Z_desktop_6511d9c`
