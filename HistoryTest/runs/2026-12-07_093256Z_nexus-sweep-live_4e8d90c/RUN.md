# 2026-12-07_093256Z_nexus-sweep-live_4e8d90c — E9a live sweep: real gateway + real nexus-runtime (qwen2.5 0.5B q8_0)

- **Date (UTC) / duration:** 2026-12-07T09:32:56Z / 25.5 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 4e8d90cc90e7a43910ef74267b062e852a774b32 (plus uncommitted changes) / claude/project-thread-hkmdqq (E9a)
- **Area / components under test:** nexus-sweep-live (integration test)
- **Machine:** cloud container

## What was tested and why

POST /v1/nexus/sweep on a gateway built from the working tree (uncommitted E9a on main 4e8d90cc) with GATEWAY_NEXUS_SWEEP=on, one HTTP node = nexus-runtime serve (nexus-engine main 8115f244, plain Ollama API on loopback) serving qwen-t (qwen2.5-0.5b-instruct q8_0 compiled with nexus-ollama, digest f31ca027). Three sweeps: until_answered over 30 slices, full over 8, and a corpus without the fact (6 slices); each has one prompt-injection slice.

## How it was run

python3 -I sweep_live.py (in this run's input folder); keys and node token are read from files and not recorded

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 25.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `4e8d90cc90e7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/sweep_live.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_093256Z_nexus-sweep-live_4e8d90c`
