# 2026-11-16_164136Z_reach_a211f5d — p2preach 0.2.0 relay, serve, dial and the egress relay-name hook (ADR-026 phase 1)

- **Date (UTC) / duration:** 2026-11-16T16:41:36Z / 57.8 s
- **Requested by / task or thread:** Design STUN auto-connect without port forwarding
- **Commit / branch / PR:** a211f5d4e2c593cf5c3e9511c934b4790d95ef20 / not recorded
- **Area / components under test:** reach (unit test)
- **Machine:** cloud container

## What was tested and why

Relay protocol, relay server, gateway tunnel, node dialer, CLI end to end on loopback, the egress relay-name hook and its env settings, with the race detector; plus govulncheck of the module.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 24, failed 1, skipped 0 (tests); exit code 1; duration 57.8 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

cd P2P-AI-Nodes/Go && go vet ./... && go test -race -count=1 ./... && govulncheck ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_164136Z_reach_a211f5d`
