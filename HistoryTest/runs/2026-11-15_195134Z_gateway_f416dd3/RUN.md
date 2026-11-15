# 2026-11-15_195134Z_gateway_f416dd3 — Go gateway suite (go1.27.3) with the failover wait and its access log fields

- **Date (UTC) / duration:** 2026-11-15T19:51:34Z / 100.3 s
- **Requested by / task or thread:** Gateway failover wait after a node fault (enterprise-release thread)
- **Commit / branch / PR:** f416dd3e03b15401bf38496356bbf635e09386ba / local/failover-when-full
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

go test ./... on this commit: the failover wait (failover_wait.go) and its failover_wait / failover_wait_ms access log fields, checked by the four failover tests.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 100.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `f416dd3e03b1` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_195134Z_gateway_f416dd3`
