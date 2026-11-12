# 2026-11-12_145521Z_compose-broker_4fbdeb6 — Python checks: hardening check, node entrypoint, shell regex bounds

- **Date (UTC) / duration:** 2026-11-12T14:55:21Z / 3.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 4fbdeb6aaf0e75c00d2ccc59a907b86542297f34 (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** compose-broker (unit test)
- **Machine:** cloud container

## What was tested and why

scripts/test_compose_hardening_check.py (the Docker socket is allowed only for the isolated broker), scripts/test_node_entrypoint.py (P2P_NODE_COMPOSE_SOCKET becomes compose_socket for the Go node only, bad paths refused), scripts/test_shell_regex_bounds.py.

## How it was run

python3 scripts/<file> for each of the three files, stopping at the first failure.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 27, failed 0, skipped 0 (tests); exit code 0; duration 3.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `4fbdeb6aaf0e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_145521Z_compose-broker_4fbdeb6`
