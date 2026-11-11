# 2026-11-11_192547Z_node-cpp_8f60aea — C++ node tests: reputation in auto re-selection

- **Date (UTC) / duration:** 2026-11-11T19:25:47Z / 11.4 s
- **Requested by / task or thread:** Decentralized-discovery-thread
- **Commit / branch / PR:** 8f60aea4e32a28997f5281447b9bbc156348da53 / claude/project-thread-placvl
- **Area / components under test:** node-cpp (unit test)
- **Machine:** cloud container

## What was tested and why

Auto re-selection reputation rule (switch only to gateways that answered the last 2 rounds and failed none of the last 4), C++ node, p2pnode_tests (unit, integration, tls, netpolicy, discovery)

## How it was run

cmake build of P2P-AI-Nodes/CPP in a scratch build dir with FetchContent sources cloned at their pinned tags (FETCHCONTENT_SOURCE_DIR_*), make p2pnode_tests, then run it; cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 11.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `8f60aea4e32a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_192547Z_node-cpp_8f60aea`
