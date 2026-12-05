# 2026-12-05_142355Z_node-go_37f62c3 — Go node full suite with the engines capability list (NR-1)

- **Date (UTC) / duration:** 2026-12-05T14:23:55Z / 43.6 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 37f62c3d2249b6df50fdd03eb486772c0f36bd98 / not recorded
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Full go test of P2P-AI-Nodes/Go after adding enginesWire (engine_lanes.go) to capabilities; includes hostile handshake feature words.

## How it was run

go test ./... -count=1 in P2P-AI-Nodes/Go, Go 1.27.4, linux/amd64 cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 7 (packages); exit code 0; duration 43.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/Go && go test ./... -count=1

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_142355Z_node-go_37f62c3`
