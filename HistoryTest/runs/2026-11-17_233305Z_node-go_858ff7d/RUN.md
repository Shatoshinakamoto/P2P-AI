# 2026-11-17_233305Z_node-go_858ff7d — p2preach and node tests after the Windows test fixes

- **Date (UTC) / duration:** 2026-11-17T23:33:05Z / 33.6 s
- **Requested by / task or thread:** picomatch/PC CI thread
- **Commit / branch / PR:** 858ff7de94fc811fd36afa516d7701960411217e (plus uncommitted changes) / claude/project-thread-jm1j5r
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

TestRelayCommandArguments hung on the Windows PC (a mode-0644 key loads there, so serve started for real) and TestHistoryFileBoundsLinksAndDrop failed its 0600 mode check on Windows. Tests now check POSIX modes on POSIX only and bound each argument case to 15 s.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 250, failed 0, skipped 1 (tests); exit code 0; duration 33.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `858ff7de94fc` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_233305Z_node-go_858ff7d`
