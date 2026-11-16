# 2026-11-16_064501Z_peer-node_62a9b7e — Where the node resolver bound applies, on the rendered Compose layouts

- **Date (UTC) / duration:** 2026-11-16T06:45:01Z / 2.4 s
- **Requested by / task or thread:** DNS bound for volunteer nodes (enterprise-release thread)
- **Commit / branch / PR:** 62a9b7e14e5b832ac57cd5c9647707937601c2d6 / local/peer-node-dns
- **Area / components under test:** peer-node (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/test_node_dns_opt.py (new): docker compose config renders the integration stack, the peer-node layouts (Go behind the relay, host Ollama, direct gateway, three second OSes in both layouts) and the volunteer layouts (own gateway, remote gateway, Windows node); dns_opt must be set where the node resolves only Compose names and unset in the direct-gateway layouts.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 0 (tests); exit code 0; duration 2.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `62a9b7e14e5b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_064501Z_peer-node_62a9b7e`
