# 2026-12-07_044156Z_gateway_47026a9 — NR-13 RS-2a: scoped admin keys admin_observe / admin_propose (GATEWAY_ADMIN_SCOPES=on), full gateway suite

- **Date (UTC) / duration:** 2026-12-07T04:41:56Z / 138.2 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 47026a9c4600442de3fb5312d7e93ffaefb44165 (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Scoped admin roles checked in Gateway.auth with a method+path allow-list: inert while off; observe reads only the listed views; propose adds two dry runs; writes, key minting, key/token lists, path tricks and the user API refused; full admin unchanged. Full gateway suite checks nothing else broke.

## How it was run

go vet ./... ; go test -count=1 -v -run AdminScope ./internal/gateway/ ; go test -count=1 ./...

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 3, failed 0, skipped 0 (tests); exit code 0; duration 138.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go vet ./... && go test -count=1 ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_044156Z_gateway_47026a9`
