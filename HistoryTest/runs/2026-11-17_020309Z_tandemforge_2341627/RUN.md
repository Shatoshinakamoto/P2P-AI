# 2026-11-17_020309Z_tandemforge_2341627 — Host runner and escape tests as an unprivileged user (private /dev/shm)

- **Date (UTC) / duration:** 2026-11-17T02:03:09Z / 19.7 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 2341627 / tandemforge:claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

hostrun policy and runner tests as uid 65534, including the new /dev/shm escape checks and the 14-check self-test

## How it was run

scratchpad run_as_nobody.sh copies the package to /tmp/tfn and runs pytest via setpriv as nobody

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 19.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2341627` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_020309Z_tandemforge_2341627`
