# 2026-11-12_060632Z_node-python_5001135 — Linux node package install.sh checks

- **Date (UTC) / duration:** 2026-11-12T06:06:32Z / 11.5 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** 500113511d4a68c06c9a5df3f27b1fb42c29ee7c / claude/project-thread-gz8gbn
- **Area / components under test:** node-python (integration test)
- **Machine:** cloud container

## What was tested and why

install, update, tamper refusals (changed/extra file, missing manifest, planted link), hostile XDG paths, path with space, launch, uninstall keeps data

## How it was run

packaging/linux/test_install.sh on the package built in the previous run, as a normal user with a temporary HOME

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 11.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `500113511d4a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_060632Z_node-python_5001135`
