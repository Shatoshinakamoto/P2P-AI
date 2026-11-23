# 2026-11-23_113939Z_volunteer-options_bb86b6e — Peer-node and bundle checks after renumbering to ADR-034

- **Date (UTC) / duration:** 2026-11-23T11:39:39Z / 3.3 s
- **Requested by / task or thread:** Bundle compose files into the volunteer app
- **Commit / branch / PR:** bb86b6eaf1deabac537ca753e38c243611f280d7 / 632
- **Area / components under test:** volunteer-options (unit test)
- **Machine:** cloud container

## What was tested and why

After merging PR 631 and renumbering the decision, the peer-node refusal message and tests must agree and the bundle list must be current.

## How it was run

setup_bundle.py check, unittest scripts.test_setup_images

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 16, failed 0, skipped 0 (tests); exit code 0; duration 3.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `bb86b6eaf1de` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_113939Z_volunteer-options_bb86b6e`
