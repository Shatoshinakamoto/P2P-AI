# 2026-11-11_193759Z_node-cpp_e8620ca — C++ node sandbox tests under ThreadSanitizer

- **Date (UTC) / duration:** 2026-11-11T19:37:59Z / 0.8 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** e8620ca60c8f44662acac316e98e4fc2fc7fa295 / claude/project-thread-gz8gbn
- **Area / components under test:** node-cpp (unit test)
- **Machine:** cloud container

## What was tested and why

The 7 sandbox_* tests built with -fsanitize=thread (data races in the forwarding threads and ~Node detach path)

## How it was run

Debug build with -fsanitize=thread, p2pnode_tests sandbox

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 7, failed 0, skipped not counted; exit code 0; duration 0.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `e8620ca60c8f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_193759Z_node-cpp_e8620ca`
