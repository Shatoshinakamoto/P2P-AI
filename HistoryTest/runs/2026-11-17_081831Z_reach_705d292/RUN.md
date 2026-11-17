# 2026-11-17_081831Z_reach_705d292 — Setup rendezvous options: volunteer reach and options tests, desktop core join files

- **Date (UTC) / duration:** 2026-11-17T08:18:31Z / 1.9 s
- **Requested by / task or thread:** ADR-026 phase 3b: rendezvous in volunteer setup
- **Commit / branch / PR:** 705d2920ead2c62ad5f0525b12db5a7b794d9308 (plus uncommitted changes) / claude/project-thread-vldxj2
- **Area / components under test:** reach (unit test)
- **Machine:** cloud container

## What was tested and why

setup.sh --rendezvous and --gateway-rendezvous (values written, refusals, overlay rendered with docker compose config), options.json against setup.sh, and the desktop core's join files (reach_rendezvous parsed only with relays, refused when empty, http, a relay name or too many; issued from P2P_REACH_RENDEZVOUS).

## How it was run

python3 -I scripts/test_volunteer_reach.py; python3 -I scripts/test_volunteer_options.py; cargo test --offline in P2P-AI-Desktop/core.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 22, failed 0, skipped 0 (tests); exit code 0; duration 1.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `705d2920ead2` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_081831Z_reach_705d292`
