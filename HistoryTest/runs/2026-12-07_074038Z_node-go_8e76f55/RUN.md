# 2026-12-07_074038Z_node-go_8e76f55 — Go node + gateway suites after merging main (PR 670) into PR 671

- **Date (UTC) / duration:** 2026-12-07T07:40:38Z / 209.2 s
- **Requested by / task or thread:** Claude (W6 thread)
- **Commit / branch / PR:** 8e76f5571a08317a668dd2c5ce1e8ab0f85c7869 / PR 671
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Node and gateway Go packages on the merge of origin/main ea8446b7 into the W6 branch

## How it was run

go test ./... -count=1 in P2P-AI-Nodes/Go and P2P-AI-Gateways/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 20, failed 0, skipped 10 (packages); exit code 0; duration 209.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

(cd P2P-AI-Nodes/Go && go test ./... -count=1) && (cd P2P-AI-Gateways/Go && go test ./... -count=1)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_074038Z_node-go_8e76f55`
