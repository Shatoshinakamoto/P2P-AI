# 2026-12-01_002247Z_p3b-gateway-sandbox_3971da4 — ADR-037 P3b: built-in tools node in the gateway (cloud)

- **Date (UTC) / duration:** 2026-12-01T00:22:47Z / 212.4 s
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 3971da49d8a84f89fe4be24d866862459d300aec / claude/project-thread-1nk409 (PR 643)
- **Area / components under test:** p3b-gateway-sandbox (unit test)
- **Machine:** cloud container

## What was tested and why

GATEWAY_SANDBOX=local (config allow-lists, a real built-in node attaching to the gateway at trust private), builtin package, setup --gateway-sandbox local/tools-node and all setup suites, options.json, entrypoint, full Go gateway and Go node suites, desktop core

## How it was run

bash p3b-tests.sh in the repository (Linux cloud container, stub container engine for setup tests; no Docker daemon, so no image build)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 136, failed 0, skipped 7 (tests); exit code 1; duration 212.4 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

run the steps in command.txt from the repository root

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_002247Z_p3b-gateway-sandbox_3971da4`
