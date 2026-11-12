# 2026-11-12_145332Z_decentralized-interop_38420b7 — Pool request through a real Go federation hub

- **Date (UTC) / duration:** 2026-11-12T14:53:32Z / 20.5 s
- **Requested by / task or thread:** Add opt-in gateway and node discovery
- **Commit / branch / PR:** 38420b7d6f1e1acafe2ace44a18de82d78fa60da / not recorded
- **Area / components under test:** decentralized-interop (integration test)
- **Machine:** cloud container

## What was tested and why

A site project chat goes to the real Go hub's pool as a hub user with X-P2P-Project and is answered by a member; the hub counts the pseudonym, not the id; plus monitor key, clusters, placement

## How it was run

node decentralized/gateway/scripts/interop-go-hub.mjs <fedhub built from cmd/federation-hub at this commit>

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 20.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `38420b7d6f1e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_145332Z_decentralized-interop_38420b7`
