# 2026-12-07_052244Z_gateway_54e0327 — Account scope operate + gateway operator token on adverts (NR-16, NR-18)

- **Date (UTC) / duration:** 2026-12-07T05:22:44Z / 157.9 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 54e0327f81f8625fce95026d6fb54d0c375706c6 (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

accounts: operate scope never default, refused at issuer and without grant, shared vector unchanged. gateway: discovery_operator settings, rotation saved before use, header on every directory, fail closed, no tokens in logs. go vet and the full Go suite.

## How it was run

go vet ./... ; targeted tests -v ; go test ./...

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 0 (tests); exit code 0; duration 157.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go vet ./... && go test -count=1 -v -run 'Operat' ./internal/accounts/ ./internal/gateway/ && go test -count=1 ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_052244Z_gateway_54e0327`
