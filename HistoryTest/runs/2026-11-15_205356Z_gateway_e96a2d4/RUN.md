# 2026-11-15_205356Z_gateway_e96a2d4 — Go gateway suite (go1.27.3) with the acknowledgement timeout and the re-plan race fix

- **Date (UTC) / duration:** 2026-11-15T20:53:56Z / 102.5 s
- **Requested by / task or thread:** Network partition chaos run (enterprise-release thread)
- **Commit / branch / PR:** e96a2d4901abec188780717c02c5d5ec8a2b2eee / local/chaos-partition
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

go test ./... on this commit: node acknowledgement timeout (node_attach_ack_test.go), its config schema entry, and the failover re-plan race fix.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 102.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `e96a2d4901ab` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_205356Z_gateway_e96a2d4`
