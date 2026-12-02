# 2026-12-02_010902Z_volunteer_f0550e1 — Compose renders a setup.sh --also-join stack (ADR-039 M1c)

- **Date (UTC) / duration:** 2026-12-02T01:09:02Z / 0.4 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** f0550e1bd165dc3a70579fc4826c9e3be77cb503 / M1c (branch claude/project-thread-b9erpn)
- **Area / components under test:** volunteer (integration test)
- **Machine:** cloud container

## What was tested and why

setup.sh --also-join output (stub engine) rendered by the real docker compose config: node secrets upstream_token_1..7, P2P_NODE_UPSTREAMS_FILE, relay targets exactly the two gateways

## How it was run

a short Python script on the test harness, then docker compose config --format json (Docker Compose v5.7.1, no daemon needed)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

see artifacts/compose_check.py: python3 compose_check.py from the repository root

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/compose_check.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-12-02_010902Z_volunteer_f0550e1`
