# 2026-11-15_064636Z_volunteer_9d49247-2 — Host Ollama pick tests rerun after the options-list comment in setup.sh

- **Date (UTC) / duration:** 2026-11-15T06:46:36Z / 1.1 s
- **Requested by / task or thread:** Restructure around one volunteer Docker setup and desktop app
- **Commit / branch / PR:** 9d492477f7908ff9b948c73c5463f9caf57bccb8 / claude/project-thread-ewve7w
- **Area / components under test:** volunteer (unit test)
- **Machine:** cloud container

## What was tested and why

setup.sh gained a comment above its option loop; rerun the Ollama pick tests and the regex bound check on this commit.

## How it was run

python3 -I scripts/test_volunteer_ollama_pick.py; python3 -I scripts/test_shell_regex_bounds.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 14, failed 0, skipped 0; exit code 0; duration 1.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/test_volunteer_ollama_pick.py && python3 -I scripts/test_shell_regex_bounds.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_064636Z_volunteer_9d49247-2`
