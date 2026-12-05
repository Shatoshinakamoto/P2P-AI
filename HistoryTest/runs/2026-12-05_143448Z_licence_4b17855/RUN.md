# 2026-12-05_143448Z_licence_4b17855 — LIC-8 CLI: p2pai Go tests incl. --licence-from-project

- **Date (UTC) / duration:** 2026-12-05T14:34:48Z / 0.5 s
- **Requested by / task or thread:** thread: Add license-aware routing and detection
- **Commit / branch / PR:** 4b17855204bcd603ec6cef0f58b73db236e17558 / not recorded
- **Area / components under test:** licence (unit test)
- **Machine:** cloud container

## What was tested and why

Go client tests incl. project_licence_test.go: fingerprints, manifests, conflicts, links/size caps, suggestion table, chat wiring against the fake gateway.

## How it was run

go test ./... -count=1 -v in P2P-AI-Clients/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 24, failed 0, skipped 0 (tests); exit code 0; duration 0.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `4b17855204bc` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_143448Z_licence_4b17855`
