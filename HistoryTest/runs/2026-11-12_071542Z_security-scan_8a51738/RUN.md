# 2026-11-12_071542Z_security-scan_8a51738 — sast_gate.py self-tests

- **Date (UTC) / duration:** 2026-11-12T07:15:42Z / 1.7 s
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 8a51738aff15d4b5e5fc1379b99e54dceb4e0a03 / local/sast
- **Area / components under test:** security-scan (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Unit tests of the SAST gate: severities, fingerprints, baseline fields, path refusal, exit codes.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 7, failed 0, skipped 0 (tests); exit code 0; duration 1.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `8a51738aff15` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_071542Z_security-scan_8a51738`
