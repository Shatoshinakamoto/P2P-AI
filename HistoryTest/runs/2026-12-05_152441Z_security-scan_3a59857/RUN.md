# 2026-12-05_152441Z_security-scan_3a59857 — RS-5 full-history secret scan of public P2P-AI and P2P-AI-IDE

- **Date (UTC) / duration:** 2026-12-05T15:24:41Z / 76.1 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 3a59857aa2a27eca7433ade647d37026434c2ccf (plus uncommitted changes) / not recorded
- **Area / components under test:** security-scan (scan test)
- **Machine:** cloud container

## What was tested and why

gitleaks over all 3248 P2P-AI commits (repo .gitleaks.toml) and 193 P2P-AI-IDE commits, before/after going public (MASTER-TODO RS-5)

## How it was run

full (non-shallow) clones; gitleaks git --redact; every finding triaged by hand in docs/security/history-scan-2026-12-05.md

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 76.1 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: partial

The command ended with exit code 0.

## How to reproduce

Check out commit `3a59857aa2a2` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_152441Z_security-scan_3a59857`
