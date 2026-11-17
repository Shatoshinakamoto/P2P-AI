# 2026-11-17_125153Z_node-python_ddcfc2b — Python node relay dial after merging main (tools_v1): reach tests with Go interop and the whole suite

- **Date (UTC) / duration:** 2026-11-17T12:51:53Z / 185.1 s
- **Requested by / task or thread:** NAT traversal thread, phase 2b part 1
- **Commit / branch / PR:** ddcfc2b179f91780eeb45ac624be24d32cbf6ca4 / claude/project-thread-vldxj2
- **Area / components under test:** node-python (integration test)
- **Machine:** cloud container

## What was tested and why

Re-check after merging main (Python node workspace tools tools_v1, PR 571) into this branch: config.py and node.py were hand-merged.

## How it was run

Same as run 2026-11-17_124717Z: p2preach from this commit (Go sources unchanged by the merge), P2PREACH_BIN set, P2P_REACH_TEST_ALLOW_ROOT=1 TEST ONLY.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 185.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ddcfc2b179f9` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_125153Z_node-python_ddcfc2b`
