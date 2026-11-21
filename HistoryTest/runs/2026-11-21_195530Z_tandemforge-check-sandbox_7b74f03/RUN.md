# 2026-11-21_195530Z_tandemforge-check-sandbox_7b74f03 — R2: mission checks confined in the OS sandbox (ordinary user, Linux)

- **Date (UTC) / duration:** 2026-11-21T19:55:30Z / 39.4 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 7b74f03 / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-check-sandbox (integration test)
- **Machine:** cloud container

## What was tested and why

As an ordinary (non-root) user, where the sandbox self-test passes: escape tests for a check (read an SSH key in the home folder, list the home folder, write outside the project, TCP to a local server, internet: all refused; writing in the project and temp folder and running git as a child: allowed), a real pytest run and a node run inside the sandbox, the switch-off path, plus the host runner's own escape and session tests and the mission runner end to end with confined checks.

## How it was run

Linux 6.18 (Landlock ABI 7, seccomp, user namespaces). A throwaway ordinary user runs pytest from a world-readable copy of the project venv; HOME is that user's home; PATH has node 22.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 39.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `7b74f03` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_195530Z_tandemforge-check-sandbox_7b74f03`
