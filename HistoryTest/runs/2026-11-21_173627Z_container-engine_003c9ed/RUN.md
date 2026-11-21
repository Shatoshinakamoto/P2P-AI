# 2026-11-21_173627Z_container-engine_003c9ed — Unit tests for the engine setting (container_engine, p2p.py, release scripts, volunteer, Dockerfile pins)

- **Date (UTC) / duration:** 2026-11-21T17:36:27Z / 14.8 s
- **Requested by / task or thread:** thread: Docker/Podman instead of WSL (W1/W2)
- **Commit / branch / PR:** 003c9edbea238af3de414f60f1070449415b0c13 / claude/project-thread-0fo2r5
- **Area / components under test:** container-engine (unit test)
- **Machine:** cloud container

## What was tested and why

Engine choice allow-list and auto order, p2p.py and release scripts following P2P_CONTAINER_ENGINE, volunteer setup/options suites after the --engine option, and the new D9 rule.

## How it was run

python3 -m pytest -q on the listed test files; engines mocked (no daemon needed).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 14.8 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

python3 -m pytest -q scripts/test_container_engine.py scripts/test_p2p_runner.py scripts/test_release.py scripts/test_release_app.py scripts/test_volunteer_*.py scripts/test_check_dockerfile_pins.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_173627Z_container-engine_003c9ed`
