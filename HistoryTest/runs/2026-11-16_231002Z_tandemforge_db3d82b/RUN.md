# 2026-11-16_231002Z_tandemforge_db3d82b — TandemForge Python suite with the inference-only P2P-AI node (ADR-0006 phase 2)

- **Date (UTC) / duration:** 2026-11-16T23:10:02Z / 53.2 s
- **Requested by / task or thread:** TandemForge interop thread, phase 2
- **Commit / branch / PR:** db3d82b / TandemForge claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

The whole TandemForge Python test suite at db3d82b, including 42 new tests in tests/test_p2pai_node.py: vendored p2pnode matches UPSTREAM.json, join file checks, owner-only files without link following, token never in errors or status, the node config forcing run_job/pulls/discovery/self-training off with its own key, consent to start, and the API routes.

## How it was run

Python 3 venv with TandemForge's requirements; pytest -q from packages/python.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 53.2 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_231002Z_tandemforge_db3d82b`
