# 2026-11-15_205202Z_gateway_e96a2d4 — Stress: the failover-wait tests 40 times while the gateway suite loads the PC

- **Date (UTC) / duration:** 2026-11-15T20:52:02Z / 100.2 s
- **Requested by / task or thread:** Network partition chaos run (enterprise-release thread)
- **Commit / branch / PR:** e96a2d4901abec188780717c02c5d5ec8a2b2eee / local/chaos-partition
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

After the race fix in the failover wait's re-plan: TestFailoverWaitsForAFullNodeAfterAFault failed once in the full suite (2026-11-15_204830Z_gateway_1188958) and never alone; this runs the three failover-wait tests 40 times each while the whole gateway suite runs alongside.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (packages); exit code 0; duration 100.2 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_205202Z_gateway_e96a2d4`
