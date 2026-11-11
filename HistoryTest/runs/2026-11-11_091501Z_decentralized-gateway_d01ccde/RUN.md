# 2026-11-11_091501Z_decentralized-gateway_d01ccde — Decentralized TS gateway tests: coordinator uses peer reputation

- **Date (UTC) / duration:** 2026-11-11T09:15:01Z / 33.2 s
- **Requested by / task or thread:** Decentralized discovery thread
- **Commit / branch / PR:** d01ccde0da8933c17d0b7c08b43cccea6834e7fc / claude/project-thread-placvl
- **Area / components under test:** decentralized-gateway (unit test)
- **Machine:** cloud container

## What was tested and why

All decentralized gateway test files after the coordinator change (peer_capacity skips stale/unreliable peers, prefers aged peers; new peer_directories_down rule)

## How it was run

npm test in decentralized/gateway (tsc build then node --test on 11 files); cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 53, failed 0, skipped 0 (packages); exit code 0; duration 33.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d01ccde0da89` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_091501Z_decentralized-gateway_d01ccde`
