# 2026-12-05_143049Z_security-audit_7521cce — Tests for the 2026-12-05 security audit fixes

- **Date (UTC) / duration:** 2026-12-05T14:30:49Z / 24.8 s
- **Requested by / task or thread:** Finish open roadmap goals across repos (audit fork)
- **Commit / branch / PR:** 7521cceaa3ee5ea74d356ea707a2cf241fd5ce41 (plus uncommitted changes) / not recorded
- **Area / components under test:** security-audit (unit test)
- **Machine:** cloud container

## What was tested and why

Re-runs the tests that cover the audit fixes: Go client toolchain pin (AUD-P2P-01), bidi/zero-width stripping in cleanLog and proposals-md (AUD-P2P-04), escaped invisible characters in tests (AUD-P2P-05), desktop-commander pin client (AUD-P2P-02).

## How it was run

bash script in the cloud container: go vet/test, vitest, node --test, pytest

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 14, failed 0, skipped 0 (packages); exit code 0; duration 24.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash scripts copied in command.txt from the repository root

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_143049Z_security-audit_7521cce`
