# 2026-11-15_204830Z_gateway_1188958 — Go gateway suite (go1.27.3) with the node acknowledgement timeout, rerun

- **Date (UTC) / duration:** 2026-11-15T20:48:30Z / 105.4 s
- **Requested by / task or thread:** Network partition chaos run (enterprise-release thread)
- **Commit / branch / PR:** 1188958c13acce7e757751dc3de5c33b3b8abe35 / local/chaos-partition
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

go test ./... on this commit: the acknowledgement timeout (node_attach_ack_test.go) and its config schema entry, after the failed run 2026-11-15_204558Z_gateway_38a12d5.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 1, skipped 0 (tests); exit code 1; duration 105.4 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `1188958c13ac` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_204830Z_gateway_1188958`
