# 2026-11-17_125134Z_gateway_e64f39d — Go gateway and contextpool after merging main (key_issuer role)

- **Date (UTC) / duration:** 2026-11-17T12:51:34Z / 100.9 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** e64f39de90c93518d1d14fd0eda02e67ad3b9b7d / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Gateway and contextpool packages on the merge of main (#573) into the housekeeping follow-up

## How it was run

go vet + go test, Go 1.27.4

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 0, skipped 0 (packages); exit code 0; duration 100.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `e64f39de90c9` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_125134Z_gateway_e64f39d`
