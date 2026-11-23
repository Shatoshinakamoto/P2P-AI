# 2026-11-23_215032Z_docs_bab6845 — Docs checks for the universal sandbox and flow file design (ADR-035)

- **Date (UTC) / duration:** 2026-11-23T21:50:32Z / 1.5 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** bab6845bfd801b3d5ec938f36668c08c381d359e / claude/project-thread-d5ie8a
- **Area / components under test:** docs (other test)
- **Machine:** cloud container

## What was tested and why

DOCUMENTATION.md freshness, relative links of the two new pages, API docs coverage (no routes added), OSV lookup of go.yaml.in/yaml/v3 v3.0.6 named in the design

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 3, failed 0, skipped 0; exit code 0; duration 1.5 s.

## Failures and analysis

check_api_docs reports 4 routes undocumented that already were on main f90d67d (/v1/projects/{}/checkpoints and three /api/auth/account routes); this PR adds no routes. OSV returned {} (no known advisories).

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `bab6845bfd80` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_215032Z_docs_bab6845`
