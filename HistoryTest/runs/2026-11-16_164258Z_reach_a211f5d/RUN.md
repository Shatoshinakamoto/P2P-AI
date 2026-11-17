# 2026-11-16_164258Z_reach_a211f5d — govulncheck of the nodes Go module after p2preach 0.2.0 (ADR-026 phase 1)

- **Date (UTC) / duration:** 2026-11-16T16:42:58Z / 2.0 s
- **Requested by / task or thread:** Design STUN auto-connect without port forwarding
- **Commit / branch / PR:** a211f5d4e2c593cf5c3e9511c934b4790d95ef20 / not recorded
- **Area / components under test:** reach (scan test)
- **Machine:** cloud container

## What was tested and why

Known vulnerabilities in the Go toolchain and module (standard library only) reachable from p2preach, p2pegress and the nodes.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 2.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/Go && govulncheck ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_164258Z_reach_a211f5d`
