# 2026-12-07_043532Z_gateway_b9478a1 — NR-13 RS-2d: gateway checks and stores routing studio presets (GATEWAY_ROUTING_PROFILES=on), full gateway suite

- **Date (UTC) / duration:** 2026-12-07T04:35:32Z / 162.6 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** b9478a1d7dead77659e30d912d42a1c442abb854 (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

New opt-in admin routes /v1/admin/routing/profiles[/check|/{name}] that validate a p2p-ai-routing-preset with the gateway's own checks (policy, route vs this gateway's tiers, fabric settings via fabricConfigFromEnv+validate) and store presets (32 max, optional 0600 file, fail closed). Tests: off by default and admin-only, 6 rule refusals, 12 hostile shapes without echo, oversize 413, store/list/get/delete/persist, cap 409, corrupt file 503, and two presets made by the real P2P-AI-Private studio (buildProfile, Private 3575044) accepted.

## How it was run

go vet ./... ; go test -count=1 -v -run RoutingPresets ./internal/gateway/ ; go test -count=1 ./...

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 0 (tests); exit code 0; duration 162.6 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_043532Z_gateway_b9478a1`
