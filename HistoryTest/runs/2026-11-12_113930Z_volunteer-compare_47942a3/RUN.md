# 2026-11-12_113930Z_volunteer-compare_47942a3 — Layout A alone, to look into its failed chats in run 113228Z

- **Date (UTC) / duration:** 2026-11-12T11:39:30Z / 75.0 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 47942a36 / claude/project-thread-zbymsc
- **Area / components under test:** volunteer-compare (manual test)
- **Machine:** cloud container

## What was tested and why

Run 2026-11-12_113228Z_volunteer-compare_47942a3 exited 0, but every chat of layout A (peer-node + separate gateway) failed with 503 and 429 while its code jobs passed. This run repeats layout A alone with the same options and follows the gateway and node logs, to find the cause.

## How it was run

projects/input/run.sh: scripts/volunteer_compare.sh --replace --layouts A --seq 20 --duration 20 with docker logs -f of the gateway and node containers. Images as built by run 113228Z (same commit). An earlier try with --seq 5 --duration 0 (11:38Z) also passed; its logs were overwritten by this run and are not kept.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Layout A worked: warm-up 3 of 3, sequential p50 9.6 ms (7 ok, 13 x 429), concurrent 3.44 ok/s (427 x 429, 333 x 503), code jobs p50 29.4 ms. The gateway log shows the errors are limits, not faults: 440 inference 429 rate_limit_exceeded (per-key 5 rps, burst 10; per-IP 20 rps), 333 inference 503 no_capacity after one node attempt (the node refused: its own 60 jobs a minute, 2 at a time). The failure of layout A in run 113228Z did not come back and its cause is not known.

passed not counted, failed not counted, skipped not counted; duration 75.0 s.

## Failures and analysis

none in this run; the earlier failure was not reproduced

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `47942a36` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dbgA_logs/compare.log`: log of the run
- `logs/dbgA_logs/gateway.log`: log of the run
- `logs/dbgA_logs/node.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/run.sh`: test project as it was given to the test
- `results/out/A.json`: result file
- `results/out/compare.md`: result file
- `results/out/isolation.json`: result file
- `results/out/resources.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_113930Z_volunteer-compare_47942a3`
