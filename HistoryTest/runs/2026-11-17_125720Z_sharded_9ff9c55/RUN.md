# 2026-11-17_125720Z_sharded_9ff9c55 — S3a: Qwen3 dense split, CPU build (plus full ctest with Qwen2)

- **Date (UTC) / duration:** 2026-11-17T12:57:20Z / 99.2 s
- **Requested by / task or thread:** thread:split-models-gpu-S3a
- **Commit / branch / PR:** 9ff9c55c872079431272f4cc52e7c8f2fa59f0d9 / 569
- **Area / components under test:** sharded (integration test)
- **Machine:** cloud container

## What was tested and why

First run of the Qwen3 forward pass in the stage executor: Qwen3-0.6B split 14:14 compared with single-node llama.cpp, plus every ctest suite with the Qwen2.5-0.5B model as a regression check.

## How it was run

CPU build -DP2PGPU_WITH_LLAMA=ON (pins as in run 2026-11-17_091006Z). Models: Qwen2.5-0.5B Q4_0 SHA-256 7671c0c3...daf6ed; Qwen/Qwen3-0.6B-GGUF rev 23749fef, Qwen3-0.6B-Q8_0.gguf SHA-256 9465e63a...3bb031 (Apache-2.0). Script s3run.sh in projects/input.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 99.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash s3run.sh <build dir>

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/s3run.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_125720Z_sharded_9ff9c55`
