# 2026-12-07_084438Z_reach-abc-merged_22832f6 — A+B+C after merging main: Go node, lanfind, gateway packages

- **Date (UTC) / duration:** 2026-12-07T08:44:38Z / 209.9 s
- **Requested by / task or thread:** W5 network reach thread, PR 683 after merging main
- **Commit / branch / PR:** 22832f69ae9e27f942c93037e509adb28d2e5d1c / 683
- **Area / components under test:** reach-abc-merged (unit test)
- **Machine:** cloud container

## What was tested and why

Regression after merging main (PRV-23b touched node_attach.go and server.go, which LAN discovery also changes).

## How it was run

go vet + go test -count=1 on P2P-AI-Gateways/Go/internal/gateway and P2P-AI-Nodes/Go/internal/node, lanfind, internal/reach.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 0 (packages); exit code 0; duration 209.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Same go test commands from the repository root.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_084438Z_reach-abc-merged_22832f6`
