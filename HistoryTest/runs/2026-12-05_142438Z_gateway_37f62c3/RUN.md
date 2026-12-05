# 2026-12-05_142438Z_gateway_37f62c3 — govulncheck symbol scan of the gateway module after NR-1..NR-4

- **Date (UTC) / duration:** 2026-12-05T14:24:38Z / 3.0 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 37f62c3d2249b6df50fdd03eb486772c0f36bd98 / not recorded
- **Area / components under test:** gateway (scan test)
- **Machine:** cloud container

## What was tested and why

Known-vulnerability scan (Go vulndb) of P2P-AI-Gateways/Go; no new dependency was added.

## How it was run

GOTOOLCHAIN=go1.27.4 go run golang.org/x/vuln/cmd/govulncheck@latest -scan symbol ./...

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 3.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && govulncheck -scan symbol ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_142438Z_gateway_37f62c3`
