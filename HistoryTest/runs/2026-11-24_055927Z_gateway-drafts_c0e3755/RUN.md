# 2026-11-24_055927Z_gateway-drafts_c0e3755 — Go gateway full module after U4a sync through drafts

- **Date (UTC) / duration:** 2026-11-24T05:59:27Z / 131.4 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** c0e37558 / PR 636
- **Area / components under test:** gateway-drafts (unit test)
- **Machine:** cloud container

## What was tested and why

All Go gateway packages after adding node copies of a draft and collections into the draft (drafts_sync_test.go).

## How it was run

go test -count=1 ./... in P2P-AI-Gateways/Go on the cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 2 (packages); exit code 0; duration 131.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c0e37558` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-24_055927Z_gateway-drafts_c0e3755`
