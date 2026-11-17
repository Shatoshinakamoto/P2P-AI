# 2026-11-17_005428Z_gateway_078432e — Go gateway suite with the host runner switches (ADR-028 phase 4)

- **Date (UTC) / duration:** 2026-11-17T00:54:28Z / 93.7 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 078432e81a8db0c689acafbebd33ad148a269680 / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Go gateway test suite after adding the sandbox record's isolation field and GATEWAY_ACCEPT_HOST_RUNNERS, GATEWAY_ACCEPT_POLICY_ONLY_RUNNERS, GATEWAY_PUBLIC_HOST_CODE. New tests in host_runner_test.go: isolation parsing (fail closed on unknown values, policy-only must say network host), the accept rules, config validation, and POST /v1/runs against a fake node for each isolation.

## How it was run

go test ./... -count=1 in P2P-AI-Gateways/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 93.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `078432e81a8d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_005428Z_gateway_078432e`
