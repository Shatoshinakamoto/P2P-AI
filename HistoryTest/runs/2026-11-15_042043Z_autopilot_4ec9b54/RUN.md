# 2026-11-15_042043Z_autopilot_4ec9b54 — autopilot

- **Date (UTC) / duration:** 2026-11-15T04:20:43Z / 0.1 s
- **Requested by / task or thread:** Design experimental autopilot and auto-improve
- **Commit / branch / PR:** 4ec9b54641c2169f4fc1bcf09b5c4461298fe8aa / not recorded
- **Area / components under test:** autopilot (other test)
- **Machine:** cloud container

## What was tested and why

Replay analysis of the archived PC eval logs (rounds 5 to 8) for the CPU speed-up plan ranks 2 and 3, with scripts/autopilot_log_replay.py: per-call generated tokens and their split, and the stall rule replayed at limits 2 to 7. No model, no network; reads only archived HistoryTest logs. Re-run of the invalid 041929Z run from the repository.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `4ec9b54641c2` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_042043Z_autopilot_4ec9b54`
