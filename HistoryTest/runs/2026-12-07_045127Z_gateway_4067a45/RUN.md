# 2026-12-07_045127Z_gateway_4067a45 — NR-13 RS-2b: master-signed observe/propose scope grants (GATEWAY_MASTER_GRANTS=on), full gateway suite

- **Date (UTC) / duration:** 2026-12-07T04:51:27Z / 140.7 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 4067a45c23b75db4f70106ea7edd0b5e1d6beb35 (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Owner opt-in to master grants: Ed25519 grant from pinned keys, bound to this gateway id, observe|propose only, <=30 days, per-request session-key proof over method/path/body hash with a one-time nonce, local revocation. Tests cover the good paths, 11 refused grants/proofs, replay, body swap, revocation, no grant access to revoke, off-by-default and 6 bad settings; the full suite checks nothing else broke.

## How it was run

go vet ./... ; go test -count=1 -v -run MasterGrant ./internal/gateway/ ; go test -count=1 ./...

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 0 (tests); exit code 0; duration 140.7 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_045127Z_gateway_4067a45`
