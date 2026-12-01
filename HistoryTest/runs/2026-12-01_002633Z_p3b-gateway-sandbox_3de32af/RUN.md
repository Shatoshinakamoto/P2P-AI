# 2026-12-01_002633Z_p3b-gateway-sandbox_3de32af — ADR-037 P3b: built-in tools node in the gateway (cloud, re-run after bundle list fix)

- **Date (UTC) / duration:** 2026-12-01T00:26:33Z / 193.2 s
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 3de32afdb0961f68ee055c550dc219c9d4b0969c / claude/project-thread-1nk409 (PR 643)
- **Area / components under test:** p3b-gateway-sandbox (unit test)
- **Machine:** cloud container

## What was tested and why

Same as 2026-12-01_002247Z after adding builtin_test.go to setup-bundle.list

## How it was run

bash p3b-tests.sh in the repository (Linux cloud container, stub engine; no Docker daemon, so no image build)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 136, failed 0, skipped 7 (tests); exit code 0; duration 193.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

run the steps in command.txt from the repository root

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_002633Z_p3b-gateway-sandbox_3de32af`
