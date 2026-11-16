# 2026-11-16_235457Z_tandemforge_d188007 — TandemForge Python suite with relay join files, p2preach supervision and discovery (ADR-0006 phase 3)

- **Date (UTC) / duration:** 2026-11-16T23:54:57Z / 56.2 s
- **Requested by / task or thread:** TandemForge interop thread, phase 3
- **Commit / branch / PR:** d188007 / TandemForge claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

The whole TandemForge Python suite at d188007, including 19 new tests in tests/test_p2pai_node_reach.py (relay join file rules, gateway_dial in the config, agent lookup by absolute path and refusal of writable or root runs, the p2preach supervisor with a stand-in agent: argv, environment allow-list, ready check, restart, stop; discovery suggest and join only open direct gateways from fresh adverts; auto mode hysteresis; the new routes) and the vendored p2pnode check against P2P-AI 9ff43ce.

## How it was run

Python 3 venv with TandemForge's requirements; pytest -q from packages/python.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 56.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd packages/python && python -m pytest -q -p no:warnings

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_235457Z_tandemforge_d188007`
