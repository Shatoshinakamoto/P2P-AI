# 2026-11-12_213719Z_peer-node-relay_46aac8e — PC check fix rerun with Docker up (all 12 relay tests)

- **Date (UTC) / duration:** 2026-11-12T21:37:19Z / 16.6 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 46aac8e351c841ba679bed538da3374408fa798d / PR #460
- **Area / components under test:** peer-node-relay (unit test)
- **Machine:** cloud container

## What was tested and why

Same check as 2026-11-12_213642Z_peer-node-relay_46aac8e, rerun after starting the Docker daemon so the 2 setup.ps1 refusal tests in the pinned pwsh container run too.

## How it was run

bash -n on scripts/setup-ps1-pc-check.sh, then python3 -I scripts/test_peer_node_relay.py -v with Docker running.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 0 (tests); exit code 0; duration 16.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `46aac8e351c8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_213719Z_peer-node-relay_46aac8e`
