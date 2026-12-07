# 2026-12-06_201737Z_desktop_ab1f199 — Desktop core builtin tests incl. install_bundled

- **Date (UTC) / duration:** 2026-12-06T20:17:37Z / 4.7 s
- **Requested by / task or thread:** native sandbox follow-ups
- **Commit / branch / PR:** ab1f1996ffb632c9c2e859731d892e4c8579f9f4 / claude/project-thread-tzb64y
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

p2p-desktop-core builtin module after adding install_bundled and parse_sums (installer-shipped native programs, SHA-256 checked).

## How it was run

cargo test --locked builtin in P2P-AI-Desktop/core

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 4.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ab1f1996ffb6` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_201737Z_desktop_ab1f199`
