# 2026-11-11_192018Z_node-go_38347ab — Go node tests with the race detector, incl. the shared self_training vectors and two fixes they found

- **Date (UTC) / duration:** 2026-11-11T19:20:18Z / 37.0 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 38347abde8b6c540815f8749524644b21991927d / claude/project-thread-wray30
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Go node module after it started reading the shared self_training cases (selftrain_vectors_test.go, TestLinuxOnBatteryVectors) and after two fixes those cases found: a quiet-hours window with a sign was accepted, and a mouse or keyboard battery counted as the machine's battery. Also covers the eval_job helpers split out for the vectors (parseEvalJob, capAnswer, evalStopReason, evalProbeEvery).

## How it was run

go test with the race detector, no cache, Go 1.24.7, Linux container. Mock gateway and mock Ollama only.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 6 (packages); exit code 0; duration 37.0 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_192018Z_node-go_38347ab`
