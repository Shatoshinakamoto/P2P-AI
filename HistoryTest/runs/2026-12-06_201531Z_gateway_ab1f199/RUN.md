# 2026-12-06_201531Z_gateway_ab1f199 — Go gateway full suite with linux.backends

- **Date (UTC) / duration:** 2026-12-06T20:15:31Z / 153.5 s
- **Requested by / task or thread:** native sandbox follow-ups
- **Commit / branch / PR:** ab1f1996ffb632c9c2e859731d892e4c8579f9f4 / claude/project-thread-tzb64y
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Go gateway module after adding GATEWAY_FLOW_LINUX_BACKENDS, owner linux_backends and flow linux.backends (ADR-057 follow-up). New tests: TestLinuxBackends (flow), TestFlowConfigLinuxBackends, TestLinuxCopyBackends.

## How it was run

go test ./... -count=1 in P2P-AI-Gateways/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 2 (packages); exit code 0; duration 153.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ab1f1996ffb6` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_201531Z_gateway_ab1f199`
