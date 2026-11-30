# 2026-11-30_073715Z_gateway-universal-copy_8bac7db — Gateway module and p2psandbox tests after the universal copy kind

- **Date (UTC) / duration:** 2026-11-30T07:37:15Z / 147.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 8bac7db1 / PR 637
- **Area / components under test:** gateway-universal-copy (unit test)
- **Machine:** cloud container

## What was tested and why

Go gateway (TestUniversalRecordParse, TestUniversalCopy, TestUniversalCopyGatewayCeiling plus all others) and p2psandbox (TestCopyKind) after ADR-035 U2a.

## How it was run

go test -count=1 ./... in P2P-AI-Gateways/Go, then ./internal/sandbox ./cmd/p2psandbox in P2P-AI-Nodes/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 2 (packages); exit code 0; duration 147.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `8bac7db1` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_073715Z_gateway-universal-copy_8bac7db`
