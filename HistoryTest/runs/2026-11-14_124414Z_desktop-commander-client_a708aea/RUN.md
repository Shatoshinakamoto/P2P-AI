# 2026-11-14_124414Z_desktop-commander-client_a708aea — Desktop Commander fixed client unit tests

- **Date (UTC) / duration:** 2026-11-14T12:44:14Z / 0.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** a708aea6d0e8a94a7ffdd403dc3f228b3cfa06e3 / claude/project-thread-zbymsc
- **Area / components under test:** desktop-commander-client (unit test)
- **Machine:** cloud container

## What was tested and why

The opt-in image's fixed MCP client without a server: argument allow-list and bounds, path checks including a symbolic link out of the workspace, the mapping to upstream tools, the tool-list digest

## How it was run

python3 -I deploy/desktop-commander/test_desktop_commander_call.py -v

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 0 (tests); exit code 0; duration 0.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `a708aea6d0e8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_124414Z_desktop-commander-client_a708aea`
