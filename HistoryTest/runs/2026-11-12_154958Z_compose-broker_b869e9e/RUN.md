# 2026-11-12_154958Z_compose-broker_b869e9e — volunteer stack with docker-tests profile, hardening check not run (PC)

- **Date (UTC) / duration:** 2026-11-12T15:49:58Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** b869e9e / not recorded
- **Area / components under test:** compose-broker (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Bring up the volunteer stack with compose.docker-tests.yml and run compose-hardening-check.py --running.

## How it was run

setup.sh --mock-ollama --no-start --force; COMPOSE_FILE and COMPOSE_PROFILES extended; docker compose up -d --wait.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd24-b869e9e` on 2026-11-12T15:49:58Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Stack came up healthy (rc=0); broker log says network none.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

The hardening check did not run: the harness called scripts/compose-hardening-check.py from deploy/volunteer (wrong path, test setup fault). Re-run as rd25.

## Verdict: invalid

The check being tested never ran.

## How to reproduce

See rd25.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd24-brokerlog.log`: log of the run
- `logs/rd24-down.log`: log of the run
- `logs/rd24-envkeys.log`: log of the run
- `logs/rd24-hardening.log`: log of the run
- `logs/rd24-ps.log`: log of the run
- `logs/rd24-setup.log`: log of the run
- `logs/rd24-up.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_154958Z_compose-broker_b869e9e`
