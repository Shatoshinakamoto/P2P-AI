# 2026-11-16_024533Z_desktop_2a0acf7 — Desktop core: writing join files (Gateway view, part 1)

- **Date (UTC) / duration:** 2026-11-16T02:45:33Z / 2.4 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 2a0acf7dd4f884ef64b13904889a90334ea369e5 (plus uncommitted changes) / not recorded
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

The core's new issue module: join file built from a gateway setup folder, parsed back by the importer, pin equal to openssl's, owner-only create-new write, refusals for every missing or bad piece; plus the existing core tests, clippy and the view's checks.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 2.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2a0acf7dd4f8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_024533Z_desktop_2a0acf7`
