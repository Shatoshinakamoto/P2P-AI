# 2026-11-23_031605Z_container-engine_82ee42d — W5: engine helpers (Python tmpfs_owner, shell container-engine.sh) and related script tests

- **Date (UTC) / duration:** 2026-11-23T03:16:05Z / 2.7 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 82ee42d3 / claude/project-thread-0fo2r5
- **Area / components under test:** container-engine (unit test)
- **Machine:** cloud container

## What was tested and why

Unit tests for scripts/container_engine.py and the new shell helper scripts/container-engine.sh (fake docker/podman on a private PATH), plus the tests of the scripts converted to the engine setting.

## How it was run

python3 -m pytest -q scripts/ -k 'engine or p2p_runner or compose or backup or ollama_models or network_check'

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 2.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `82ee42d3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_031605Z_container-engine_82ee42d`
