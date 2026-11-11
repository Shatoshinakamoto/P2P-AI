# 2026-11-11_191837Z_node-python_38347ab — Python node tests incl. idle-time self-training (shared self_training vectors, eval_job worker)

- **Date (UTC) / duration:** 2026-11-11T19:18:37Z / 92.9 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 38347abde8b6c540815f8749524644b21991927d / claude/project-thread-wray30
- **Area / components under test:** node-python (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Python node test suite after adding the self_training block, the idle detector, the idle-work gate and the eval_job worker (ADR-023 slice S2b, part 1). tests/test_selftrain.py runs the 238 shared self_training cases from spec/vectors.json and drives the node against mock gateway and mock Ollama servers.

## How it was run

pytest from a scratch virtualenv (pytest only; the node itself needs no new package), Python 3.13, Linux container. No real model: Ollama is the in-process mock. The one Windows-only test (ctypes readings) is skipped here.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 772, failed 0, skipped 6; exit code 0; duration 92.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `38347abde8b6` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_191837Z_node-python_38347ab`
