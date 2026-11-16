# 2026-11-16_070124Z_peer-node_d194c90 — Linux retest: node DNS bound, peer-node relay and volunteer roles

- **Date (UTC) / duration:** 2026-11-16T07:01:24Z / 4.7 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** d194c9005f91c5c2a24ea31ccf4a686da5df60b0 / claude/project-thread-oh8gfg
- **Area / components under test:** peer-node (integration test)
- **Machine:** cloud container

## What was tested and why

The dns_opt bound on the default Go node layouts (not direct-gateway), plus the two suites the Windows PC could not run (its run was recorded invalid). Required before merge; GitHub Actions minutes are used up so this local Linux run clears merge.

## How it was run

Each script run in turn in the cloud Linux container with Docker Compose v5.6.1, branch rebased on main 6fdb0b8.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 25, failed 0, skipped 2 (tests); exit code 0; duration 4.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d194c9005f91` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_070124Z_peer-node_d194c90`
