# 2026-11-15_174200Z_gateway_5a5fed7 — PR 496 retest after merging main 4c190ec (PR 495): vet, full Go suite, race on new tests, compose wiring and hardening

- **Date (UTC) / duration:** 2026-11-15T17:42:00Z / 144.6 s
- **Requested by / task or thread:** thread: Optimize GPU model and test runs
- **Commit / branch / PR:** 5a5fed7f4cff84dddc8eb2a7c026b48a4c45fd58 / 496
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Retest of PR 496 on top of main after PR 495 (instant pickup, scheduler latency score) landed, before merging 496.

## How it was run

bash check2.sh <repo>: go vet ./...; go test -count=1 ./...; race detector on the size preset tests; scripts/check_embed_wiring.sh.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 1 (packages); exit code 0; duration 144.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash scripts/check_embed_wiring.sh; (cd P2P-AI-Gateways/Go && go vet ./... && go test ./...)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_174200Z_gateway_5a5fed7`
