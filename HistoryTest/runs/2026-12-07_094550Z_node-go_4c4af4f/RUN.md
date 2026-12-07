# 2026-12-07_094550Z_node-go_4c4af4f — Go node: master-signed verified-hub list (ADR-039 follow-up)

- **Date (UTC) / duration:** 2026-12-07T09:45:50Z / 59.7 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 4c4af4f4ca9f129bf705a73503b579923abd0407 / not recorded
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Go node module (go vet + go test ./...), including master_list_test.go: shared TS vector, hostile documents, root-key config, DiscoverOrchestrators with master_root_keys

## How it was run

cd P2P-AI-Nodes/Go && go vet ./... && go test -count=1 ./...

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 16, failed 0, skipped 7 (packages); exit code 0; duration 59.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `4c4af4f4ca9f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_094550Z_node-go_4c4af4f`
