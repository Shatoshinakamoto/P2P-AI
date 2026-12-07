# 2026-12-07_070536Z_gateway_d0a42dd — After merging main 911513e3 (PR 665): full accounts + gateway suites

- **Date (UTC) / duration:** 2026-12-07T07:05:36Z / 155.2 s
- **Requested by / task or thread:** Fix main's failing gateway tests
- **Commit / branch / PR:** d0a42dd8c9526c8a8c0e8dba13fa6790f143fed8 / claude/project-thread-hlp7xw
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Full Go accounts and gateway packages after taking PR 665's versions of the shadow and boards tests; vet linux + windows

## How it was run

bash -c go vet + go test -count=1

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 0, skipped 0 (packages); exit code 0; duration 155.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d0a42dd8c952` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_070536Z_gateway_d0a42dd`
