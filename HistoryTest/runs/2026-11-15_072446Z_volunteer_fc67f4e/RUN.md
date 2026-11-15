# 2026-11-15_072446Z_volunteer_fc67f4e — Ollama pick, options list, regex bounds rerun on the roles commit

- **Date (UTC) / duration:** 2026-11-15T07:24:46Z / 1.2 s
- **Requested by / task or thread:** Restructure around one volunteer Docker setup and desktop app
- **Commit / branch / PR:** fc67f4e6810852a79b0fcc4c9dc953c294f55310 / claude/project-thread-ewve7w
- **Area / components under test:** volunteer (unit test)
- **Machine:** cloud container

## What was tested and why

Rerun the earlier volunteer checks on the final setup.sh and options.json: Ollama pick (14), options checker tests (13), check, render --check, shell regex bounds.

## How it was run

see command.txt

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 27, failed 0, skipped 0; exit code 0; duration 1.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/test_volunteer_ollama_pick.py && python3 -I scripts/test_volunteer_options.py && python3 -I scripts/volunteer_options.py check && python3 -I scripts/volunteer_options.py render --check && python3 -I scripts/test_shell_regex_bounds.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_072446Z_volunteer_fc67f4e`
