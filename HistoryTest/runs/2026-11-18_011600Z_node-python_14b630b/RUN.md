# 2026-11-18_011600Z_node-python_14b630b — Node Python tests after the Windows fixes

- **Date (UTC) / duration:** 2026-11-18T01:16:00Z / 184.0 s
- **Requested by / task or thread:** PC CI green thread
- **Commit / branch / PR:** 14b630bb4b72fa04fb42b3ad71befae86506221e (plus uncommitted changes) / claude/project-thread-jm1j5r
- **Area / components under test:** node-python (unit test)
- **Machine:** cloud container

## What was tested and why

local-ci test-all stopped at Node Python on the Windows PC: toolkit digest mismatch (CRLF checkout), the breaker test (a connect timeout was hidden by the status cache), and two tests with POSIX-only absolute paths. Fixes: .gitattributes -text for toolkits, ollama _status_read raises when the breaker is open, OS-absolute paths in the tests, plus a new regression test.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 184.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `14b630bb4b72` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-18_011600Z_node-python_14b630b`
