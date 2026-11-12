# 2026-11-12_012419Z_peer-node_b82545b — Peer node setup: release images and the new --web option (setup.sh with a stub-free --no-start run)

- **Date (UTC) / duration:** 2026-11-12T01:24:19Z / 1.9 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** b82545b4cc1b6837d32f4f3210fd23fc53225cf4 / claude/project-thread-zbymsc
- **Area / components under test:** peer-node (unit test)
- **Machine:** cloud container

## What was tested and why

setup.sh writes the web runner settings and COMPOSE_PROFILES only for --web docs|open with the Go node, keeps them commented out otherwise, refuses unknown modes and other node languages without writing .env; the release-image rules of earlier tests still hold.

## How it was run

python3 -I scripts/test_setup_images.py (real bash and docker CLI for the host check, --no-start, temporary copies of deploy/peer-node). Docker 29 / Compose v5.6.1 in the cloud container.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 15, failed 0, skipped 0 (tests); exit code 0; duration 1.9 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_012419Z_peer-node_b82545b`
