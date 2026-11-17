# 2026-11-17_063744Z_desktop_31077f5 — Desktop app checks for the mission and experimental controls (admin port step 4)

- **Date (UTC) / duration:** 2026-11-17T06:37:44Z / 17.2 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 31077f57a27724d78153973b4c06e71069a2ec64 / claude/project-thread-1y6zcp
- **Area / components under test:** desktop (e2e test)
- **Machine:** cloud container

## What was tested and why

Core and Tauri shell fmt, clippy and tests (4 new in experimental_control.rs), 16 model/view tests, typecheck, build and the UI smoke test, now 42 checks: the new one covers Cancel changing nothing, pause, resume, stop shown only when allowed, the dossier with hostile output kept as text, the missions switch and idle evaluations. Every step is chained with &&, so a failing step fails the run (the previous run skipped the core tests after a fmt failure and is marked invalid).

## How it was run

see command.txt

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 17.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

see command.txt

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_063744Z_desktop_31077f5`
