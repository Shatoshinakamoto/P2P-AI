# 2026-11-17_015600Z_desktop_e072fff — PC build dk12: the window-check fixes (Windows, release exe)

- **Date (UTC) / duration:** 2026-11-17T01:56:00Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** e072fff8 / not recorded
- **Area / components under test:** desktop (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Full Windows build of the desktop app at e072fff8 (the three window-check fixes): npm ci, type check, view tests, audit, core and shell fmt, clippy -D warnings, Rust tests, release exe.

## How it was run

dk12-build.cmd from the source tarball, run hidden on the PC; log copied in with the D: volume label and serial redacted

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 51, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `e072fff8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk12/dk12.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_015600Z_desktop_e072fff`
