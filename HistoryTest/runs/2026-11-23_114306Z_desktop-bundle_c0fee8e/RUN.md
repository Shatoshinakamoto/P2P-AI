# 2026-11-23_114306Z_desktop-bundle_c0fee8e — Pre-merge checks of PR 632 on top of main with PR 625

- **Date (UTC) / duration:** 2026-11-23T11:43:06Z / 120.1 s
- **Requested by / task or thread:** Bundle compose files into the volunteer app
- **Commit / branch / PR:** c0fee8e7c3f7b705ee2a394f7f0c881a15e78f9e / 632
- **Area / components under test:** desktop-bundle (unit test)
- **Machine:** cloud container

## What was tested and why

PR 625 changed compose files, 20 Dockerfiles and setup.sh; the bundle list must be current and the bundled setup, options and peer-node tests must still pass before 632 merges.

## How it was run

setup_bundle.py check, volunteer_options.py check, unittest scripts.test_setup_images, cargo test in P2P-AI-Desktop/core, cargo test in app/src-tauri, npm test in app

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 16, failed 0, skipped 0 (tests); exit code 0; duration 120.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c0fee8e7c3f7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_114306Z_desktop-bundle_c0fee8e`
