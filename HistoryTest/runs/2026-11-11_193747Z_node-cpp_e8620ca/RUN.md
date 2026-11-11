# 2026-11-11_193747Z_node-cpp_e8620ca — C++ node tests with sandbox job forwarding

- **Date (UTC) / duration:** 2026-11-11T19:37:47Z / 12.0 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** e8620ca60c8f44662acac316e98e4fc2fc7fa295 / claude/project-thread-gz8gbn
- **Area / components under test:** node-cpp (unit test)
- **Machine:** cloud container

## What was tested and why

Every C++ node test (p2pnode_tests), including 7 new sandbox_* tests against a fake p2psandbox runner on a Unix socket

## How it was run

cmake build (deps from local copies verified by the pinned SHA-256, FETCHCONTENT_FULLY_DISCONNECTED) and p2pnode_tests on the cloud Linux container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 84, failed 0, skipped not counted; exit code 0; duration 12.0 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_193747Z_node-cpp_e8620ca`
