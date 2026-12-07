# 2026-12-07_104643Z_gateway-go_dd9db9e — Restore CWF-17 and settings-share disk copy lost in squash merge #676

- **Date (UTC) / duration:** 2026-12-07T10:46:43Z / 142.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** dd9db9ed / not recorded
- **Area / components under test:** gateway-go (unit test)
- **Machine:** cloud container

## What was tested and why

PR #676 (725ec9cc) reverted f8bce260/4c3697d5 (CWF-17) and 91b1e5ec/64418a5e (settings-share disk copy); cherry-picked back onto main, full gateway package tests + vet

## How it was run

go vet + go test ./internal/gateway/ in P2P-AI-Gateways/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

See log: ok line = all gateway tests pass

passed 0, failed 1, skipped 0 (tests); exit code 1; duration 142.3 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `dd9db9ed` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_104643Z_gateway-go_dd9db9e`
