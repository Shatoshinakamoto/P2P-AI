# 2026-12-07_072005Z_scripts_482f1e0 — API docs coverage, licence mirror sync check, setup bundle list check

- **Date (UTC) / duration:** 2026-12-07T07:20:05Z / 1.2 s
- **Requested by / task or thread:** W6 security leftovers thread
- **Commit / branch / PR:** 482f1e079ab5d5211205a989054c8a8e142ca33c / claude/project-thread-2g6zsr
- **Area / components under test:** scripts (unit test)
- **Machine:** cloud container

## What was tested and why

check_api_docs gaps closed (16 routes documented) and its unit tests; the CLI licence mirror the closed TODO(security) points at is still in sync with the gateway registry; the desktop setup-bundle list includes the new files.

## How it was run

python3 scripts/check_api_docs.py; python3 scripts/test_check_api_docs.py; python3 scripts/licence_mirror_sync_check.py; python3 scripts/test_licence_mirror_sync_check.py; python3 scripts/setup_bundle.py check (cloud Linux, Python 3).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 15, failed 0, skipped 0 (tests); exit code 0; duration 1.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `482f1e079ab5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_072005Z_scripts_482f1e0`
