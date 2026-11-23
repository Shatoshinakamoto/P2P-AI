# 2026-11-23_095909Z_desktop-bundle_14259fc — Desktop core tests incl. bundle and virt

- **Date (UTC) / duration:** 2026-11-23T09:59:09Z / 5.0 s
- **Requested by / task or thread:** bundle-setup-thread
- **Commit / branch / PR:** 14259fc8c38b839c95d1f5d180576789a83ef198 / claude/project-thread-owmik4
- **Area / components under test:** desktop-bundle (unit test)
- **Machine:** cloud container

## What was tested and why

p2p-desktop-core unit and integration tests after embedding the setup files (bundle.rs), virtualization help (virt.rs), recommended options and P2P_WINDOWS_AUTO read-back.

## How it was run

cargo test in P2P-AI-Desktop/core (Linux, rustc 1.97.0)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 5.0 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_095909Z_desktop-bundle_14259fc`
