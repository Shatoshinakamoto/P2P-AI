# 2026-11-23_150331Z_supply-chain_618470f — cargo audit of the desktop app lockfile after the cookie bump

- **Date (UTC) / duration:** 2026-11-23T15:03:31Z / 1.4 s
- **Requested by / task or thread:** ide-tf-finish-thread
- **Commit / branch / PR:** 618470f05f6c752bfafc510c49a251d743902a71 / 634
- **Area / components under test:** supply-chain (scan test)
- **Machine:** cloud container

## What was tested and why

Confirm RUSTSEC-2026-0594 is gone after cookie 0.18.3.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 1.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `618470f05f6c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_150331Z_supply-chain_618470f`
