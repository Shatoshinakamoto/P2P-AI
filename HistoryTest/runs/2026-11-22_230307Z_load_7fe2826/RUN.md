# 2026-11-22_230307Z_load_7fe2826 — load_test.py unit tests (partial report, keep-awake, refusals)

- **Date (UTC) / duration:** 2026-11-22T23:03:07Z / 5.7 s
- **Requested by / task or thread:** admin checks, soak and real-model tests thread
- **Commit / branch / PR:** 7fe2826b68a7a59a0e8b59b622a0d7914402e1e6 / #620
- **Area / components under test:** load (unit test)
- **Machine:** cloud container

## What was tested and why

New unit tests for the partial report written every window, the final report replacing it, the admin key never reaching output, the atomic write, and the target/option refusals.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 0 (tests); exit code 0; duration 5.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `7fe2826b68a7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-22_230307Z_load_7fe2826`
