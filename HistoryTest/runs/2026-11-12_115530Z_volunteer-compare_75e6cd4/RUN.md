# 2026-11-12_115530Z_volunteer-compare_75e6cd4 — Layout B alone, to look into its 502 answers in the full comparison

- **Date (UTC) / duration:** 2026-11-12T11:55:30Z / 75.0 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 75e6cd40 / #385
- **Area / components under test:** volunteer-compare (manual test)
- **Machine:** cloud container

## What was tested and why

In runs 2026-11-12_113228Z and 2026-11-12_114440Z layout B (all-in-one node attached to the separate gateway) had 6 x 502 upstream_error and lower throughput. This run measures layout B alone, with the same options, and follows the gateway and node logs.

## How it was run

projects/input/run.sh: scripts/volunteer_compare.sh --replace --layouts B --seq 20 --duration 20 with docker logs -f of both containers. Images as built by run 2026-11-12_113228Z (commit 47942a3 code; 75e6cd4 changed only setup.sh and the e2e script).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Layout B alone worked like A and C: sequential p50 11.7 ms with no errors, concurrent 3.07 ok/s, errors only 382 x 429 rate_limit_exceeded and 377 x 503 no_capacity (the limits), no 502. So the 502s came from running B right after A on the same gateway: A's node had left, but the gateway kept it routable for the heartbeat timeout (30 s) and work sent to it waited and failed. Fixed in commit f64d55e (a node that closes its held heartbeat leaves routing at once); verified by runs 2026-11-12_115915Z_node-pickup_d8783f5 and 2026-11-12_120154Z_volunteer-compare_d8783f5.

passed not counted, failed not counted, skipped not counted; duration 75.0 s.

## Failures and analysis

none in this run

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `75e6cd40` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dbgB_logs/compare.log`: log of the run
- `logs/dbgB_logs/gateway.log`: log of the run
- `logs/dbgB_logs/node.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/run.sh`: test project as it was given to the test
- `results/out/B.json`: result file
- `results/out/compare.md`: result file
- `results/out/isolation.json`: result file
- `results/out/resources.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_115530Z_volunteer-compare_75e6cd4`
