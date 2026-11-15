# 2026-11-15_204558Z_gateway_38a12d5 — Go gateway suite (go1.27.3) with the node acknowledgement timeout

- **Date (UTC) / duration:** 2026-11-15T20:45:58Z / 116.6 s
- **Requested by / task or thread:** Network partition chaos run (enterprise-release thread)
- **Commit / branch / PR:** 38a12d5746304ae78609b8aac9ee9e6c0dab0031 / local/chaos-partition
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

go test ./... on this commit: a job a silent node never acknowledges fails over after GATEWAY_NODE_ACK_TIMEOUT_SEC (new node_attach_ack_test.go, 3 tests).

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 1, skipped 0 (tests); exit code 1; duration 116.6 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `38a12d574630` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_204558Z_gateway_38a12d5`
