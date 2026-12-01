# 2026-12-01_014423Z_p3-pc-local-ci_11562a9 — local-ci on the owner's PC for PR 643 head 11562a9b

- **Date (UTC) / duration:** 2026-12-01T01:44:23Z / not recorded
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 11562a9b / PR 643
- **Area / components under test:** p3-pc-local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Scheduled local checks, test-all

## How it was run

PC scheduled task 'P2P-AI local checks' (scripts/local_ci.py once)

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

test-all FAIL at step 2 after 5m06s: Gateway Go now passed; Node Go package builtin failed TestPeerIDIsStableAndKeyOwnerOnly ('key file mode -rw-rw-rw-').

passed 0, failed 1, skipped not counted.

## Failures and analysis

Windows reports 0666 for NTFS files; the test now checks POSIX modes on Unix only (162a513b).

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `11562a9b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_014423Z_p3-pc-local-ci_11562a9`
