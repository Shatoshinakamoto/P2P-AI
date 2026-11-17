# 2026-11-17_033735Z_tandemforge_e2874b5 — Process sessions end to end through the embedded P2P-AI node (host-os, as an ordinary user)

- **Date (UTC) / duration:** 2026-11-17T03:37:35Z / 5.7 s
- **Requested by / task or thread:** TandemForge interop thread: phase 5a process sessions
- **Commit / branch / PR:** e2874b5 / claude/project-thread-c44h2m (test harness at e2874b5)
- **Area / components under test:** tandemforge (e2e test)
- **Machine:** cloud container

## What was tested and why

P2P-AI MockGateway signs session_open/session_op; TandemForge's vendored p2pnode Node forwards them unchanged over the Unix socket; TandemForge's host runner server verifies each envelope and runs the session in the Linux OS sandbox (host-os). Checks capabilities, holding the runner, policy on every start, stdin/stdout through the node, no SSH key read, no network, close cleanup, the ended reason, the runner free afterwards and the audit log.

## How it was run

Script tf_session_e2e.py (copy in artifacts) run by session_e2e_as_nobody.sh as uid 65534 with copies of the venv, TandemForge packages/python and P2P-AI-Nodes/Python (for tests/mocks.py).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 5, skipped 0 (packages); exit code 1; duration 5.7 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `e2874b5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/session_e2e_as_nobody.sh`: other evidence
- `artifacts/tf_session_e2e.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_033735Z_tandemforge_e2874b5`
