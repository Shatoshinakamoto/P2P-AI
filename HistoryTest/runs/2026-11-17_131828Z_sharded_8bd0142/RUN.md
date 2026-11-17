# 2026-11-17_131828Z_sharded_8bd0142 — S3b Qwen3 MoE stages, CPU: full ctest + split vs llama.cpp on Qwen3 dense and tiny qwen3moe

- **Date (UTC) / duration:** 2026-11-17T13:18:28Z / 239.9 s
- **Requested by / task or thread:** thread: split models across machines with GPU backends (S3b)
- **Commit / branch / PR:** 8bd01424804ebb9e757b35d6cefbd39166e75713 (plus uncommitted changes) / claude/project-thread-6ls8ie
- **Area / components under test:** sharded (integration test)
- **Machine:** cloud container

## What was tested and why

Checks the new qwen3moe (mixture-of-experts) forward pass of the sharded stage executor on the CPU backend, plus the qwen3moe metadata refusal cases, and re-runs the whole C++ suite for regressions.

## How it was run

Cloud container, CPU build (P2PGPU_WITH_LLAMA=ON, llama.cpp from local clone). s3brun.sh regenerates three tiny random qwen3moe GGUFs with tools/make_tiny_qwen3moe.py (seed 1234, 4 layers, 8 experts top-2, tokenizer copied from Qwen3-0.6B), runs ctest with Qwen2.5-0.5B, then test_sharded (2-stage split over mTLS-less test rig, compared token by token with single-node llama.cpp) on Qwen3-0.6B-Q8_0 and each fixture.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 2, skipped 0 (packages); exit code 1; duration 239.9 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `8bd01424804e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/make_tiny_qwen3moe.py`: test project as it was given to the test
- `projects/input/s3brun.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_131828Z_sharded_8bd0142`
