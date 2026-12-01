# 2026-12-01_000517Z_p3a-node-roles_5f6fe4c — ADR-037 P3a: node roles, tool host, gateway tools node (cloud)

- **Date (UTC) / duration:** 2026-12-01T00:05:17Z / 72.5 s
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 5f6fe4cb9dc5dfa75936376ef5d6672dde51ee94 / claude/project-thread-1nk409
- **Area / components under test:** p3a-node-roles (unit test)
- **Machine:** cloud container

## What was tested and why

Setup flags --node-role/--gateway-sandbox/--tool-host, options.json, entrypoint role, Go gateway tool host + local peers, Go node roles, desktop core read-back

## How it was run

bash p3a-tests.sh in the repository (Linux cloud container, stub container engine for setup tests)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 135, failed 0, skipped 7 (tests); exit code 0; duration 72.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash scripts in the run's command.txt from the repository root

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_000517Z_p3a-node-roles_5f6fe4c`
