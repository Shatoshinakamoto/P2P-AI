# 2026-11-17_091317Z_gateway_36a3944 — Go gateway full test suite with the key_issuer role

- **Date (UTC) / duration:** 2026-11-17T09:13:17Z / 107.0 s
- **Requested by / task or thread:** Sweep open security to-dos
- **Commit / branch / PR:** 36a39446210b9b37933a5ed8dceb6a0f0e962825 / claude/project-thread-1x3ij1
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

New key_issuer role (create user keys, delete only its own, 403 elsewhere, rate limit, Redis and state-file persistence of the issuer) and the rest of the gateway suite for regressions in auth and key handling.

## How it was run

go vet ./... && go test -count=1 ./...

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 0 (packages); exit code 0; duration 107.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `36a39446210b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091317Z_gateway_36a3944`
