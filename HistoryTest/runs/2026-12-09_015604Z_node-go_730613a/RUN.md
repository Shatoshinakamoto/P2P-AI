# 2026-12-09_015604Z_node-go_730613a — Offline lab: nodes sandbox/node/lab packages

- **Date (UTC) / duration:** 2026-12-09T01:56:04Z / 54.2 s
- **Requested by / task or thread:** Claude (session_01NgztdtcVdn1HNDhw3HkRhu)
- **Commit / branch / PR:** 730613ab / claude/project-thread-j7pi3z
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Go unit tests for the lab runner mode + egress canaries + attestation (internal/sandbox/lab*), the chat-only model broker (internal/node/lab_broker*), and the native scanner/report/triage (internal/lab).

## How it was run

go test ./internal/sandbox/ ./internal/node/ ./internal/lab/ -count=1

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 3, failed 0, skipped 0 (packages); exit code 0; duration 54.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/Go && go test ./internal/sandbox/ ./internal/node/ ./internal/lab/ -count=1

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-09_015604Z_node-go_730613a`
