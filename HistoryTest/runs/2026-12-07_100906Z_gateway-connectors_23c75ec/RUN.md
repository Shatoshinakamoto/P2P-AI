# 2026-12-07_100906Z_gateway-connectors_23c75ec — CN3 GitHub example + all connector tests

- **Date (UTC) / duration:** 2026-12-07T10:09:06Z / 1.9 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 23c75ec38167f370e9148f8008e0e29b63069145 / not recorded
- **Area / components under test:** gateway-connectors (unit test)
- **Machine:** cloud container

## What was tested and why

The GitHub example catalog passes the gateway's catalog checks; all connector tests

## How it was run

go test -count=1 -v -run 'TestConnector|TestSSEFind|TestGitHubCatalogExample' ./internal/gateway/

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 14, failed 0, skipped 0 (tests); exit code 0; duration 1.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `23c75ec38167` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_100906Z_gateway-connectors_23c75ec`
