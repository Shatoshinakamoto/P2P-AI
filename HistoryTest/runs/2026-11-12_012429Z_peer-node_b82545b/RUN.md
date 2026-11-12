# 2026-11-12_012429Z_peer-node_b82545b — Compose hardening check: peer node with every profile (init, sandbox, web), public gateway, egress stack

- **Date (UTC) / duration:** 2026-11-12T01:24:29Z / 0.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** b82545b4cc1b6837d32f4f3210fd23fc53225cf4 / claude/project-thread-zbymsc
- **Area / components under test:** peer-node (scan test)
- **Machine:** cloud container

## What was tested and why

Every service of deploy/peer-node/compose.yml with the profiles init, sandbox and web (incl. the new egress and web services) keeps cap_drop ALL, no-new-privileges, the default seccomp profile, a read-only root, memory and process limits, no host namespaces, no docker.sock and no public port.

## How it was run

scripts/compose-hardening-check.py --placeholders (static: docker compose config), for deploy/peer-node/compose.yml with --profile init --profile sandbox --profile web. The public gateway file is checked by its own run of the PC batch (it publishes its ports by design, --allow-public-ports).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `b82545b4cc1b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_012429Z_peer-node_b82545b`
