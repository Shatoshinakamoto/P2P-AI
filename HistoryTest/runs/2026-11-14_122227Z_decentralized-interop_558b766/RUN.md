# 2026-11-14_122227Z_decentralized-interop_558b766 — Project pin through a real Go federation hub

- **Date (UTC) / duration:** 2026-11-14T12:22:27Z / 20.6 s
- **Requested by / task or thread:** Add opt-in gateway and node discovery
- **Commit / branch / PR:** 558b76612516e02b507a390adde738ea2668ba95 / not recorded
- **Area / components under test:** decentralized-interop (integration test)
- **Machine:** cloud container

## What was tested and why

Site project pinned to cluster eu-west; pool request with X-P2P-Project-Cluster answered by the real Go hub's member; plus the earlier hub checks

## How it was run

node decentralized/gateway/scripts/interop-go-hub.mjs <fedhub built from cmd/federation-hub at this commit>

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 20.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `558b76612516` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_122227Z_decentralized-interop_558b766`
