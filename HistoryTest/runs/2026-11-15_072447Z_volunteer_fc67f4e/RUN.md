# 2026-11-15_072447Z_volunteer_fc67f4e — Compose hardening check of deploy/volunteer/compose.yml with the node scale setting

- **Date (UTC) / duration:** 2026-11-15T07:24:47Z / 0.2 s
- **Requested by / task or thread:** Restructure around one volunteer Docker setup and desktop app
- **Commit / branch / PR:** fc67f4e6810852a79b0fcc4c9dc953c294f55310 / claude/project-thread-ewve7w
- **Area / components under test:** volunteer (scan test)
- **Machine:** cloud container

## What was tested and why

compose.yml gained scale: ${P2P_NODE_SCALE:-1} on p2p-node; check that the file still resolves and every service keeps its hardening.

## How it was run

compose-hardening-check.py --placeholders --allow-public-ports (the gateway publishes its ports on purpose) with profiles gateway, ollama, linux, web; docker compose config only, nothing starts.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/compose-hardening-check.py --placeholders --allow-public-ports -f deploy/volunteer/compose.yml --profile gateway --profile ollama --profile linux --profile web

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_072447Z_volunteer_fc67f4e`
