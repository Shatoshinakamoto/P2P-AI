# 2026-11-15_210536Z_gateway_a89ef66 — Go gateway suite (go1.27.3) with the silent-after-answer rule

- **Date (UTC) / duration:** 2026-11-15T21:05:36Z / 107.3 s
- **Requested by / task or thread:** Network partition chaos run (enterprise-release thread)
- **Commit / branch / PR:** a89ef664eda30f8e345f29551515612f977b8b27 / local/chaos-partition
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

go test ./... on this commit: a node that asked to be held and does not heartbeat again within GATEWAY_NODE_ACK_TIMEOUT_SEC plus its hold counts as gone (two new tests in node_attach_ack_test.go).

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 107.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `a89ef664eda3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_210536Z_gateway_a89ef66`
