# 2026-11-12_073145Z_sandbox-sessions_a442c7a — Sandbox session e2e after the Git Bash changes (Linux unchanged)

- **Date (UTC) / duration:** 2026-11-12T07:31:45Z / 1.8 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** a442c7a7d0244b7233e19139ff35c434022a703b / claude/project-thread-zbymsc
- **Area / components under test:** sandbox-sessions (e2e test)
- **Machine:** cloud container

## What was tested and why

scripts/sandbox-session-e2e.sh after adding the Git Bash path handling and GOOS=linux for the client: the six checks against a freshly built runner container on Linux, to show nothing changed there. The Windows run is in the PC batch.

## How it was run

scripts/sandbox-session-e2e.sh (builds deploy/Dockerfile.sandbox; Go 1.27.4, Docker, cloud Linux)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 1.8 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `a442c7a7d024` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_073145Z_sandbox-sessions_a442c7a`
