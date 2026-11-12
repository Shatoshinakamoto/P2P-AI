# 2026-11-12_022245Z_gateway_ddf22cc — Per-project share_experience switch: deliberate faults

- **Date (UTC) / duration:** 2026-11-12T02:22:45Z / 53.6 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** ddf22cc8879650197d4baf55eebb8f5d0f3dc078 / not recorded
- **Area / components under test:** gateway (other test)
- **Machine:** cloud container

## What was tested and why

Seven deliberate faults in the S3b switch of the Go gateway (both call-site guards removed, the helper ignoring the flag or defaulting off, the API accepting any type, the API or the view not inverted). Each must make the S3b tests fail.

## How it was run

scratchpad s3b_mutate.py: edits one spot, runs go test ./internal/gateway -run TestExperienceProject, restores the file; cloud runner. The script is kept in artifacts/.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 53.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ddf22cc88796` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/s3b_mutate.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_022245Z_gateway_ddf22cc`
