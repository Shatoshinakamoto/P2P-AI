# 2026-11-17_132313Z_sharded_8bd0142 — S3b diagnostic: Q8_0 MoE fixtures vs llama.cpp with an f32 KV cache baseline (temporary patch)

- **Date (UTC) / duration:** 2026-11-17T13:23:13Z / 119.7 s
- **Requested by / task or thread:** thread: split models across machines with GPU backends (S3b)
- **Commit / branch / PR:** 8bd01424804ebb9e757b35d6cefbd39166e75713 (plus uncommitted changes) / claude/project-thread-6ls8ie
- **Area / components under test:** sharded (integration test)
- **Machine:** cloud container

## What was tested and why

Finds out why the Q8_0 MoE fixtures differ from llama.cpp in run 2026-11-17_131828Z: is it the MoE graph, or llama.cpp's f16 KV cache and flash attention against the stage runtime's f32 KV cache?

## How it was run

Same commit 8bd0142 plus input/baseline-f32kv.patch (one line in gguf_inference.cpp: llama.cpp context with f32 K/V cache and flash attention off; used only by the test baseline here, not committed). CPU build rebuilt with the patch, then test_sharded on each tiny qwen3moe fixture.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 119.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `8bd01424804e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/baseline-f32kv.patch`: test project as it was given to the test
- `projects/input/make_tiny_qwen3moe.py`: test project as it was given to the test
- `projects/input/s3brun.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_132313Z_sharded_8bd0142`
