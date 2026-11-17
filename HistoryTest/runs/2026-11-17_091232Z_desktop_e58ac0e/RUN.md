# 2026-11-17_091232Z_desktop_e58ac0e — Connectivity page after merging main's Security page: core, shell, UI tests and smoke (rerun 2)

- **Date (UTC) / duration:** 2026-11-17T09:12:32Z / 23.0 s
- **Requested by / task or thread:** NAT traversal thread, phase 5
- **Commit / branch / PR:** e58ac0e6fb5c98b263f1fe11b266c65c55e14dcb / 567
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

Re-check of PR 567 after merging main (the Security page, PR 568), cargo fmt, and using main's shared read_env.

## How it was run

cargo fmt/clippy/test in core and the Tauri shell, tsc, node tests, vite build, Playwright UI smoke with mocked IPC.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 17, failed 0, skipped 0 (packages); exit code 0; duration 23.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `e58ac0e6fb5c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091232Z_desktop_e58ac0e`
