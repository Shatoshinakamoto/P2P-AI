# 2026-11-17_124344Z_release_479c891 — release.py, release_app.py and local_ci unit tests after the PC-run fixes

- **Date (UTC) / duration:** 2026-11-17T12:43:44Z / 9.1 s
- **Requested by / task or thread:** ship-signed-installers
- **Commit / branch / PR:** 479c8915ab022218f09fb5f6af7270c417fcbb3c / 564
- **Area / components under test:** release (unit test)
- **Machine:** cloud container

## What was tested and why

Key preflight (3 new tests), Rust 1.93 builder pin, merge of main

## How it was run

python3 -I scripts/test_release.py; test_release_app.py; test_local_ci.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 73, failed 1, skipped 0; exit code 0; duration 9.1 s.

## Failures and analysis

Products.test_peer_node_lists_every_sandbox_image_with_the_setup_script_names fails on main too (desktop-commander sandbox missing from release.py IMAGES); not this PR's

## Verdict: partial

The command ended with exit code 0.

## How to reproduce

Check out commit `479c8915ab02` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_124344Z_release_479c891`
