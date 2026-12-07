# 2026-12-07_202607Z_gateway_d266dc6 — Gateway opt-in runtime routing (ADR-048/049/050)

- **Date (UTC) / duration:** 2026-12-07T20:26:07Z / 146.0 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** d266dc6ce8d3b007703c9f285c304d04b7b6a414 (plus uncommitted changes) / claude/project-thread-s9djwn
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Full Go gateway test suite after adding ctx affinity, exact KV, prefix affinity, tier spill and the result_copy request flag

## How it was run

go vet and go test ./... -count=1 in P2P-AI-Gateways/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 146.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d266dc6ce8d3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_202607Z_gateway_d266dc6`
