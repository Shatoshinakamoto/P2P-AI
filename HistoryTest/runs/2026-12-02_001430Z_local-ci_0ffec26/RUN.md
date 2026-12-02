# 2026-12-02_001430Z_local-ci_0ffec26 — PC local-ci PR 653 (M1a): test-all re-run pass

- **Date (UTC) / duration:** 2026-12-02T00:14:30Z / 925.0 s
- **Requested by / task or thread:** Plan multi-gateway nodes and orchestrators / M1a
- **Commit / branch / PR:** 0ffec26dd46878f848bafc41015e97714dfe222c / 653
- **Area / components under test:** local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

One re-run of test-all after the go vet toolchain panic

## How it was run

local_ci.py once --check test-all --force on the PC

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped not counted; duration 925.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `0ffec26dd468` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-02_001430Z_local-ci_0ffec26`
