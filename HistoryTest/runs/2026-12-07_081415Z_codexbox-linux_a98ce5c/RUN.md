# 2026-12-07_081415Z_codexbox-linux_a98ce5c — OSV.dev scan of p2p-codexbox-linux Cargo.lock

- **Date (UTC) / duration:** 2026-12-07T08:14:15Z / 2.2 s
- **Requested by / task or thread:** ADR-039 M11 thread
- **Commit / branch / PR:** a98ce5c168eefbfdeea98f2642f03b3cf340580b / claude/project-thread-bfm2wz
- **Area / components under test:** codexbox-linux (scan test)
- **Machine:** cloud container

## What was tested and why

Every crates.io package in P2P-AI-Nodes/codexbox-linux/Cargo.lock checked against OSV.dev (querybatch) after semver-compatible updates

## How it was run

python3 osv_lock.py (copied to projects/input) against api.osv.dev; reachability of the remaining findings analysed in docs/features/codex-linux-sandbox.md section 5

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 2.2 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: partial

The command ended with exit code 0.

## How to reproduce

Check out commit `a98ce5c168ee` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/osv_lock.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_081415Z_codexbox-linux_a98ce5c`
