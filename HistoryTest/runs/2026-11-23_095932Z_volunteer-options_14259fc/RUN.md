# 2026-11-23_095932Z_volunteer-options_14259fc — Options list, setup bundle list and peer-node deprecation tests

- **Date (UTC) / duration:** 2026-11-23T09:59:32Z / 6.4 s
- **Requested by / task or thread:** bundle-setup-thread
- **Commit / branch / PR:** 14259fc8c38b839c95d1f5d180576789a83ef198 / claude/project-thread-owmik4
- **Area / components under test:** volunteer-options (unit test)
- **Machine:** cloud container

## What was tested and why

options.json against setup.sh (recommended key, --windows-auto, --images internal flag), the generated reference page, the embedded file list, and the ADR-033 refusal of deprecated node languages in deploy/peer-node.

## How it was run

volunteer_options.py check and render --check; setup_bundle.py check; test_volunteer_options.py; pytest test_setup_images.py test_peer_node_relay.py; bash -n setup.sh

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 19, failed 0, skipped 0 (tests); exit code 0; duration 6.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `14259fc8c38b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_095932Z_volunteer-options_14259fc`
