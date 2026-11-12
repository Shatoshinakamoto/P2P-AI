# 2026-11-12_213642Z_peer-node-relay_46aac8e — PC check fix: -Lang rust with -CaFile accepted (direct layout)

- **Date (UTC) / duration:** 2026-11-12T21:36:42Z / 2.9 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 46aac8e351c841ba679bed538da3374408fa798d / PR #460
- **Area / components under test:** peer-node-relay (unit test)
- **Machine:** cloud container

## What was tested and why

After PC run rd42 reported 4 failures from a stale expectation, scripts/setup-ps1-pc-check.sh now expects setup.ps1 -Lang rust -CaFile -NoStart to succeed with compose.direct-gateway.yml and the relay warning. This run checks the edited script parses and the relay unit tests (setup.sh direct layout for rust, setup.ps1 refusals in a pinned pwsh container) still pass.

## How it was run

bash -n on the edited PC check script, then python3 -I scripts/test_peer_node_relay.py -v (needs Docker for the pwsh container tests).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 10, failed 0, skipped 2 (tests); exit code 0; duration 2.9 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_213642Z_peer-node-relay_46aac8e`
