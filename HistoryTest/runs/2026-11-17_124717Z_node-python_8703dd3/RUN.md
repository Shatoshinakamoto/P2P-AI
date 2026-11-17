# 2026-11-17_124717Z_node-python_8703dd3 — Python node in-process relay dial (reach.relays), with interop against the real Go relay and gateway agent

- **Date (UTC) / duration:** 2026-11-17T12:47:17Z / 167.0 s
- **Requested by / task or thread:** NAT traversal thread, phase 2b part 1
- **Commit / branch / PR:** 8703dd3bf6b7d95a041f68d90820c453fa723aea / claude/project-thread-vldxj2
- **Area / components under test:** node-python (integration test)
- **Machine:** cloud container

## What was tested and why

The Python node's own relay dial (p2pnode/reach.py): allow-lists, config rules, a fake TLS relay (DIAL line, OK, ERR codes, wrong certificate, second relay, TLS end to end), interop with p2preach relay + p2preach serve built from this commit; and the whole Python node suite for regressions.

## How it was run

p2preach built with go1.27.4 from P2P-AI-Nodes/Go; P2PREACH_BIN set; P2P_REACH_TEST_ALLOW_ROOT=1 (TEST ONLY, the cloud runner is root); pytest on P2P-AI-Nodes/Python/tests.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 167.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `8703dd3bf6b7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_124717Z_node-python_8703dd3`
