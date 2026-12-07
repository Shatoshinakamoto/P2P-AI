# 2026-12-07_080852Z_codexbox-linux_47549fc — p2p-codexbox-linux unit tests + clippy

- **Date (UTC) / duration:** 2026-12-07T08:08:52Z / 4.1 s
- **Requested by / task or thread:** ADR-039 M11 thread
- **Commit / branch / PR:** 47549fcf66d45f84200d78107c964321bb46e98c (plus uncommitted changes) / claude/project-thread-bfm2wz
- **Area / components under test:** codexbox-linux (unit test)
- **Machine:** cloud container

## What was tested and why

Rust unit tests of the Codex Linux helper (command line, bubblewrap rules, permission profile parsed by Codex's own type, Codex-stage restriction) and clippy

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 4.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `47549fcf66d4` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_080852Z_codexbox-linux_47549fc`
