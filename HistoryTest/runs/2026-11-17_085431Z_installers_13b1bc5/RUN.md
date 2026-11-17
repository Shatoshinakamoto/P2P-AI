# 2026-11-17_085431Z_installers_13b1bc5 — Linux .deb/.rpm bundle of the desktop app with the new bundle settings (re-run)

- **Date (UTC) / duration:** 2026-11-17T08:54:31Z / 35.7 s
- **Requested by / task or thread:** ship-signed-installers
- **Commit / branch / PR:** 13b1bc570320c611f33f7c71a0b31f0da46922f6 / claude/project-thread-mf0qoc
- **Area / components under test:** installers (build test)
- **Machine:** cloud container

## What was tested and why

tauri build --bundles deb,rpm on the committed tauri.conf.json; checks the .deb installs LICENSE, NOTICE and THIRD-PARTY-NOTICES.txt

## How it was run

Cloud container with libwebkit2gtk-4.1-dev librsvg2-dev, host Rust 1.97, Node 22; not the pinned builder image (no Docker in the cloud). Re-run of 2026-11-17_085339Z_installers_13b1bc5 with the pipe fix

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed not counted, skipped not counted; exit code 0; duration 35.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `13b1bc570320` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/bundle-linux.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_085431Z_installers_13b1bc5`
