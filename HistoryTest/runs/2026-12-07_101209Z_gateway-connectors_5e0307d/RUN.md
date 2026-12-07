# 2026-12-07_101209Z_gateway-connectors_5e0307d — CN3 connector tests after merging main (PR 697)

- **Date (UTC) / duration:** 2026-12-07T10:12:09Z / 21.6 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 5e0307dd878033346c523210bf662cd8c584799e / not recorded
- **Area / components under test:** gateway-connectors (unit test)
- **Machine:** cloud container

## What was tested and why

Connector tests incl. the GitHub example on the merge of main

## How it was run

go test -count=1 -v -run 'TestConnector|TestSSEFind|TestGitHubCatalogExample' ./internal/gateway/

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 14, failed 0, skipped 0 (tests); exit code 0; duration 21.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `5e0307dd8780` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_101209Z_gateway-connectors_5e0307d`
