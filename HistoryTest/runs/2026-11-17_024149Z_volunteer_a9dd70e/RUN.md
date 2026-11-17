# 2026-11-17_024149Z_volunteer_a9dd70e — Linux list, Website overlay: options check, setup tests, Dockerfile pins

- **Date (UTC) / duration:** 2026-11-17T02:41:49Z / 2.1 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** a9dd70e89f8d51b83433438ba8f64b0411307c57 / not recorded
- **Area / components under test:** volunteer (unit test)
- **Machine:** cloud container

## What was tested and why

options.json against setup.sh (new Linux choices, Website options), setup.sh role tests incl. website, pin check incl. Dockerfile.sandbox.dev-all-debian12

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 13, failed 0, skipped 0 (tests); exit code 0; duration 2.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `a9dd70e89f8d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_024149Z_volunteer_a9dd70e`
