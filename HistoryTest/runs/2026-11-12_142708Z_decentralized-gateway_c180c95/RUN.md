# 2026-11-12_142708Z_decentralized-gateway_c180c95 — Hub clusters: gateway unit tests

- **Date (UTC) / duration:** 2026-11-12T14:27:08Z / 33.1 s
- **Requested by / task or thread:** Add opt-in gateway and node discovery
- **Commit / branch / PR:** c180c95aa0c4b3e52e7eca0afccf8f8cebf71ad2 / not recorded
- **Area / components under test:** decentralized-gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Gateway suite incl. cluster shaping, clusterRequest allow-list, admin-key-only writes, cluster routes (403 off, 400 bad names, 409 passthrough, audit)

## How it was run

npm test in decentralized/gateway

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 69, failed 0, skipped 0 (packages); exit code 0; duration 33.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c180c95aa0c4` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_142708Z_decentralized-gateway_c180c95`
