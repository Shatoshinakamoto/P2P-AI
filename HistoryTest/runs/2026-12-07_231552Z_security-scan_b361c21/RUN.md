# 2026-12-07_231552Z_security-scan_b361c21 — RS-5 refresh: full-history secret scan of the three public repos

- **Date (UTC) / duration:** 2026-12-07T23:15:52Z / 0.0 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** b361c21ebfe4054d29beb3e364882e997f7bd257 / not recorded
- **Area / components under test:** security-scan (scan test)
- **Machine:** cloud container

## What was tested and why

gitleaks 8.30.1 git mode --log-opts=--all --redact on full clones of P2P-AI (own config + ignore file), nexus-engine (default rules) and P2P-AI-IDE; redacted per-file summary

## How it was run

gitleaks git --log-opts=--all --redact --report-format json; then a summary script that prints rule/file/count only

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

git clone https://github.com/Shatoshinakamoto/P2P-AI.git && gitleaks git --config .gitleaks.toml --log-opts=--all --redact P2P-AI (same for nexus-engine and P2P-AI-IDE)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_231552Z_security-scan_b361c21`
