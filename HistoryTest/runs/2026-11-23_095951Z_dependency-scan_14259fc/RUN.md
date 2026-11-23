# 2026-11-23_095951Z_dependency-scan_14259fc — OSV lookup for rfd 0.15.4 and windows-sys 0.59.0

- **Date (UTC) / duration:** 2026-11-23T09:59:51Z / 0.5 s
- **Requested by / task or thread:** bundle-setup-thread
- **Commit / branch / PR:** 14259fc8c38b839c95d1f5d180576789a83ef198 / claude/project-thread-owmik4
- **Area / components under test:** dependency-scan (scan test)
- **Machine:** cloud container

## What was tested and why

The two crates the folder dialog adds to the Tauri shell's Cargo.lock.

## How it was run

POST https://api.osv.dev/v1/query for each crate and version (crates.io ecosystem)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `14259fc8c38b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_095951Z_dependency-scan_14259fc`
