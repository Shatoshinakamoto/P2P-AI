# 2026-11-15_074346Z_volunteer_3069a4a — Volunteer setup checks after the Windows curl hint

- **Date (UTC) / duration:** 2026-11-15T07:43:46Z / 1.8 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** 3069a4af55601e15fd276f840f1fd0cfdf85584e (plus uncommitted changes) / PR #493
- **Area / components under test:** volunteer (unit test)
- **Machine:** cloud container

## What was tested and why

setup.sh syntax, roles, Ollama pick, options list check and render, regex bounds, after adding --ssl-no-revoke to the Windows hint

## How it was run

bash cloudchk.sh (artifact), stub programs, no Docker

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 24, failed 0, skipped 0 (tests); exit code 0; duration 1.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/test_volunteer_roles.py; python3 -I scripts/test_volunteer_ollama_pick.py; python3 -I scripts/test_volunteer_options.py; python3 -I scripts/volunteer_options.py check; python3 -I scripts/volunteer_options.py render --check

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/cloudchk.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_074346Z_volunteer_3069a4a`
