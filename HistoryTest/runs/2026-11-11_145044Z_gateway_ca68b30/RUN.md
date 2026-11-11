# 2026-11-11_145044Z_gateway_ca68b30 — Go gateway: the experience tests by name (sharing through a federation hub, ADR-023 slice S3)

- **Date (UTC) / duration:** 2026-11-11T14:50:44Z / 3.9 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** ca68b30b58bb64ac1964d1cb6244221f189b4a97 / claude/project-thread-wray30
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

The experience-store and experience-sharing tests of the Go gateway, run verbosely so each test and its result is in the log: the wire check of a shared record, end to end between a real hub and real member gateways, trust levels, a hostile member against the hub, a hostile hub command against a member, an older hub, batch rounds and merging, the foreign store's caps and file checks, the API and the three settings.

## How it was run

go test ./internal/gateway -race -count=1 -v -run 'ParseSharedRecord|Experience' in P2P-AI-Gateways/Go on a cloud Linux container. Hub and members are real gateway instances in one process over loopback TLS; the log also holds the gateways' request logs.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 17, failed 0, skipped 0 (tests); exit code 0; duration 3.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ca68b30b58bb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_145044Z_gateway_ca68b30`
