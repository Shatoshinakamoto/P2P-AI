# 2026-12-07_203653Z_gateway_2b4d86a — Gateway reach operator statistics (ADR-026 5b)

- **Date (UTC) / duration:** 2026-12-07T20:36:53Z / 150.2 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 2b4d86ac22f4a1e6ab665ded3e789de9079eb081 / claude/project-thread-s9djwn
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Full Go gateway suite after adding the relay/rendezvous stats tap and GET /v1/admin/reach/stats

## How it was run

go vet and go test ./... -count=1 in P2P-AI-Gateways/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 150.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2b4d86ac22f4` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_203653Z_gateway_2b4d86a`
