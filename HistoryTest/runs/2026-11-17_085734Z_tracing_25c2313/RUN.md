# 2026-11-17_085734Z_tracing_25c2313 — Volunteer --tracing option: setup, options list, compose hardening, desktop core

- **Date (UTC) / duration:** 2026-11-17T08:57:34Z / 26.0 s
- **Requested by / task or thread:** Add end-to-end request tracing
- **Commit / branch / PR:** 25c231379a53b860c4e752a131d8988365ee23f7 / claude/project-thread-j5b45a
- **Area / components under test:** tracing (integration test)
- **Machine:** cloud container

## What was tested and why

setup.sh --tracing adds compose.tracing.yml for roles both and gateway and is refused for role node; options.json agrees with setup.sh and the compose files; the overlay keeps the hardening rules; the desktop app core still reads the options list.

## How it was run

python3 -m unittest scripts.test_volunteer_roles scripts.test_volunteer_options; python3 scripts/volunteer_options.py check; compose-hardening-check.py on compose.yml + compose.tracing.yml (profile gateway) and on docker-compose.yml; cargo test in P2P-AI-Desktop/core

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 32, failed 0, skipped 0 (tests); exit code 0; duration 26.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `25c231379a53` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_085734Z_tracing_25c2313`
