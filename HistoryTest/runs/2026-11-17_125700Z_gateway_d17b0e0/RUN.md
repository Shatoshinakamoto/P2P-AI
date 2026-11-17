# 2026-11-17_125700Z_gateway_d17b0e0 — Go gateway module, full test suite, after A2b (hub carries accounts)

- **Date (UTC) / duration:** 2026-11-17T12:57:00Z / 117.6 s
- **Requested by / task or thread:** Universal accounts thread, phase A2b
- **Commit / branch / PR:** d17b0e0a6fe8dc386121bf2bca0d0939578cd501 / claude/project-thread-xj1lbo
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Full Go module test run (gateway, accounts and the rest) after adding ADR-030 phase A2b: hub API at the account service, fed_accounts announcement and revocations, audience binding, member acceptance.

## How it was run

go test -count=1 ./... in P2P-AI-Gateways/Go with GOTOOLCHAIN=go1.27.4 (the go.mod toolchain).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 2 (packages); exit code 0; duration 117.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d17b0e0a6fe8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_125700Z_gateway_d17b0e0`
