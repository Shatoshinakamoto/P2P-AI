# 2026-12-07_200413Z_gateway_1c5b78e — Gateway Go suite after chat channels bridge and browser bundle (PRV-23m)

- **Date (UTC) / duration:** 2026-12-07T20:04:13Z / 166.6 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 1c5b78e8dadfbab2f8f14a915f36ef7f231ccc6c / claude/project-thread-s9djwn
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

All Go gateway packages after channels.go, channels_platforms.go and the browser tool bundle

## How it was run

go test ./... -count=1 in P2P-AI-Gateways/Go on the cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 166.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `1c5b78e8dadf` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_200413Z_gateway_1c5b78e`
