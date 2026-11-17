# 2026-11-17_085241Z_release_13b1bc5 — release.py unit tests incl. new multi-arch and sign --dir checks

- **Date (UTC) / duration:** 2026-11-17T08:52:41Z / 0.4 s
- **Requested by / task or thread:** ship-signed-installers
- **Commit / branch / PR:** 13b1bc570320c611f33f7c71a0b31f0da46922f6 / claude/project-thread-mf0qoc
- **Area / components under test:** release (unit test)
- **Machine:** cloud container

## What was tested and why

release.py's unit suite after adding publish --platforms and sign --dir; 6 new tests

## How it was run

python3 -I scripts/test_release.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 35, failed 1, skipped 0; exit code 1; duration 0.4 s.

## Failures and analysis

Products.test_peer_node_lists_every_sandbox_image_with_the_setup_script_names fails on main 56e497b too (desktop-commander-debian12 sandbox image is not in release.py IMAGES); not caused by this change, all 6 new tests pass

## Verdict: partial

The command ended with exit code 1.

## How to reproduce

Check out commit `13b1bc570320` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_085241Z_release_13b1bc5`
