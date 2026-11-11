# 2026-11-11_092020Z_history-test_2694222 — Recorder unit tests after the wider secret-name rule

- **Date (UTC) / duration:** 2026-11-11T09:20:20Z / 0.2 s
- **Requested by / task or thread:** Design experimental autopilot and auto-improve
- **Commit / branch / PR:** 26942228dfd1b195810091c35846eed90db693a3 / claude/project-thread-nnbpxn
- **Area / components under test:** history-test (unit test)
- **Machine:** cloud container

## What was tested and why

The recorder's own tests after its redaction rule was changed twice while importing the first PC logs: a compose configuration dump can hold GATEWAY_SIGNING_KEY, which the first rule set did not blank, so every setting named like a key, seed, salt or credential is now blanked; names that say public (gateway_public_key_hex, PUBKEY_FILE) are left alone, because blanking them flagged runs other threads had already recorded. The tests cover both directions.

## How it was run

Python unittest in isolated mode from the repository root. No network, no Docker.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 17, failed 0, skipped 0 (tests); exit code 0; duration 0.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/test_history_test.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_092020Z_history-test_2694222`
