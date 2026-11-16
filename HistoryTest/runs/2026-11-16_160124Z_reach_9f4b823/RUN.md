# 2026-11-16_160124Z_reach_9f4b823 — p2preach 0.1.0 phase 0a: reach package and command tests, vet, 60 s fuzz of the STUN parser

- **Date (UTC) / duration:** 2026-11-16T16:01:24Z / 68.0 s
- **Requested by / task or thread:** Design STUN auto-connect without port forwarding
- **Commit / branch / PR:** 9f4b823e603d548ca737e558a29638d987e37bb9 / not recorded
- **Area / components under test:** reach (unit test)
- **Machine:** cloud container

## What was tested and why

New STUN codec (RFC 5769 vectors, hostile input), NAT classification against fake STUN servers (cone, symmetric, open, unknown, no_udp), forged answers from a wrong source, private STUN servers refused by default, responder amplification and rate limits, p2preach argument checks (fail closed).

## How it was run

go vet, go test -count=1 -v on ./cmd/p2preach and ./internal/reach, then go test -fuzz=FuzzParse -fuzztime=60s; Go 1.27.4 toolchain.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 17, failed 0, skipped 0 (tests); exit code 0; duration 68.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/Go && go vet ./cmd/p2preach ./internal/reach && go test -count=1 -v ./cmd/p2preach ./internal/reach && go test -run='^$' -fuzz=FuzzParse -fuzztime=60s ./internal/reach

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_160124Z_reach_9f4b823`
