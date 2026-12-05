# 2026-12-05_185231Z_deps-bump_3c8a238 — Dependabot PRs 650-652 merged onto main ab8b4063: pins, hashes, QUIC tests, pip-audit

- **Date (UTC) / duration:** 2026-12-05T18:52:31Z / 2.8 s
- **Requested by / task or thread:** Merge ready open pull requests
- **Commit / branch / PR:** 3c8a2385a079eefcf9eba93e893cd336afc555cf / PR 650+651+652
- **Area / components under test:** deps-bump (scan test)
- **Machine:** cloud container

## What was tested and why

Checks the three dependabot PRs (setup-go 7.1.0 / sbom-action 0.24.4, base-image digest refresh incl. ollama 0.40.19, aioquic 1.9.2 + numpy 2.5.5) before merging them, combined on a local merge of main ab8b4063.

## How it was run

Local merge of the three PR heads onto origin/main; script verify_deps.sh: check-dockerfile-pins, YAML parse of ci-cd.yml, hash-locked install of node-punch.txt, hash-locked numpy download, pytest tests/test_reach_quic.py, pip-audit of both locks. Docker builds not run (no daemon in cloud).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 2.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

git merge pr650 pr651 pr652 onto main; bash verify_deps.sh <venv>

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/verify_deps.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_185231Z_deps-bump_3c8a238`
