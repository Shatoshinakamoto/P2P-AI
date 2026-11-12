# 2026-11-12_071540Z_security-scan_8a51738 — SAST: Bandit, gosec (Windows and Linux targets), Semgrep, gate against the reviewed baseline

- **Date (UTC) / duration:** 2026-11-12T07:15:40Z / 0.2 s
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 8a51738aff15d4b5e5fc1379b99e54dceb4e0a03 / local/sast
- **Area / components under test:** security-scan (scan test)
- **Machine:** user PC (Windows)

## What was tested and why

First SAST run of the repository (outline: SAST missing from the pipeline). Bandit 1.9.4 over the Python code, gosec v2.30.0 over both Go modules for GOOS=windows and GOOS=linux, Semgrep 1.184.0 p/default (Docker image semgrep/semgrep:1.184.0 sha256:cc1b6826...). The gate compares high-severity findings with .sast-baseline.json.

## How it was run

Scanners run by hand with the commands of the CI job 'sast' (gosec once more with GOOS=linux); reports in results/. Then scripts/sast_gate.py check with all six reports.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

105 high-severity findings, 58 distinct after de-duplication, all reviewed and in the baseline; 0 new. Two findings were real and fixed in this commit before the baseline was written: node workspace search followed symlinks (gosec G122) and the conformance runner started npm through cmd.exe (Bandit B602). All severities: Bandit 152, gosec 244 (Windows targets), Semgrep 60.

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.2 s.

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
- `results/bandit.json`: result file
- `results/gosec-P2P-AI-Gateways.json`: result file
- `results/gosec-P2P-AI-Nodes.json`: result file
- `results/gosec-linux-P2P-AI-Gateways.json`: result file
- `results/gosec-linux-P2P-AI-Nodes.json`: result file
- `results/semgrep.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_071540Z_security-scan_8a51738`
