# 2026-12-07_195052Z_gateway_ed37e02 — Gateway Go suite after open hub joins with operator identity (NR-18 follow-up)

- **Date (UTC) / duration:** 2026-12-07T19:50:52Z / 149.5 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** ed37e027c0d3b3a468b1471365f971c72e56edee / PR 710 (claude/project-thread-s9djwn)
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

All Go gateway packages after GATEWAY_FEDERATION_HUB_OPERATOR / GATEWAY_FEDERATION_OPERATOR (federation_hub_operator.go) and the shared operator signer

## How it was run

go test ./... -count=1 in P2P-AI-Gateways/Go on the cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 149.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ed37e027c0d3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_195052Z_gateway_ed37e02`
