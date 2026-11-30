# 2026-11-30_082736Z_codex-joint_0150275 — Gateway parses the real codex-elevated record

- **Date (UTC) / duration:** 2026-11-30T08:27:36Z / 1.0 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 01502757 / PR 637
- **Area / components under test:** codex-joint (unit test)
- **Machine:** cloud container

## What was tested and why

TestCodexElevatedRecordFromPC (the PC record above as test data) and TestSandboxBackendParse.

## How it was run

go test -count=1 -run in P2P-AI-Gateways/Go/internal/gateway

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 0, skipped 0 (tests); exit code 0; duration 1.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `01502757` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_082736Z_codex-joint_0150275`
