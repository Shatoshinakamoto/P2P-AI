# 2026-12-07_093601Z_nexus-sweep-live_4e8d90c — E9a live sweep (final build: candidate from the most likely slice): real gateway + real nexus-runtime (qwen2.5 0.5B q8_0

- **Date (UTC) / duration:** 2026-12-07T09:36:01Z / 79.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 4e8d90cc90e7a43910ef74267b062e852a774b32 (plus uncommitted changes) / claude/project-thread-hkmdqq (E9a)
- **Area / components under test:** nexus-sweep-live (integration test)
- **Machine:** cloud container

## What was tested and why

Same setup as run 2026-12-07_093342Z (real gateway + nexus-runtime serve on loopback, qwen-t = qwen2.5-0.5b-instruct q8_0, digest f31ca027; nexus-engine 8115f244) with the final E9a build (gateway binary sha256 prefix b724f6ec75915ece): the unverified candidate now comes from the most likely slice. Three sweeps, each with one prompt-injection slice.

## How it was run

python3 -I sweep_live.py (input folder); keys and node token are read from files and not recorded

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 79.3 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_093601Z_nexus-sweep-live_4e8d90c`
