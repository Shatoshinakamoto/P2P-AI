# 2026-12-01_071158Z_volunteer-setup_3946d1b — E1b volunteer setup tests incl. --nexus

- **Date (UTC) / duration:** 2026-12-01T07:11:58Z / 12.0 s
- **Requested by / task or thread:** Nexus runtime thread, ADR-038 E1
- **Commit / branch / PR:** 3946d1b9228bf6564fe8c3e01437f8853a9c4245 / PR 648
- **Area / components under test:** volunteer-setup (unit test)
- **Machine:** cloud container

## What was tested and why

deploy/volunteer/setup.sh tests (roles, options, ps1 launcher, images, hardware, join, Ollama pick) with the new --nexus cases: overlay, token secret shape and kept across --force, P2P_NEXUS_REF a full commit id, refusals for --role gateway and --node-role tools; options.json check and rendered page.

## How it was run

python3 -I on each script listed in command.txt

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 102, failed 0, skipped 6 (tests); exit code 0; duration 12.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

see command.txt

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_071158Z_volunteer-setup_3946d1b`
