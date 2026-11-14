# 2026-11-14_124428Z_desktop-commander_a708aea — Desktop Commander upstream tools, real stack

- **Date (UTC) / duration:** 2026-11-14T12:44:28Z / 17.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** a708aea6d0e8a94a7ffdd403dc3f228b3cfa06e3 / claude/project-thread-zbymsc
- **Area / components under test:** desktop-commander (e2e test)
- **Machine:** cloud container

## What was tested and why

The opt-in dc_* tools end to end: Go gateway, Go node and a hardened runner of a TEST ONLY stand-in of the desktop-commander-debian12 image (the release image's dev-core part cannot be built behind the cloud proxy). Reads a source file and a PDF, lists, file info, content and name search, workspace-relative paths, hostile arguments and the server's other tools refused

## How it was run

python3 -I scripts/desktop_commander_stack_e2e.py --image p2p-ai/test-standin-sandbox:desktop-commander

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 17.2 s.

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
- `projects/input/Dockerfile.desktop-commander-standin`: test project as it was given to the test
- `projects/input/README.txt`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_124428Z_desktop-commander_a708aea`
