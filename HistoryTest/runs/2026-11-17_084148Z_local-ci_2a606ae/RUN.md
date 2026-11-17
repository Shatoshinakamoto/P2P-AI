# 2026-11-17_084148Z_local-ci_2a606ae — local_ci.py unit + end-to-end tests (fake gh, local origin)

- **Date (UTC) / duration:** 2026-11-17T08:41:48Z / 8.8 s
- **Requested by / task or thread:** Restore automatic checks without Actions minutes
- **Commit / branch / PR:** 2a606ae2cb2fb9236c03edc0e686740937d087e5 / not recorded
- **Area / components under test:** local-ci (unit test)
- **Machine:** cloud container

## What was tested and why

Config allow-lists, fork/author filter, env scrubbing, process-tree timeout, lock, and a full pass with a local git origin and fake gh posting statuses.

## How it was run

python3 -I -m unittest discover -s scripts -p test_local_ci.py -v

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 23, failed 0, skipped 0 (tests); exit code 0; duration 8.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2a606ae2cb2f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084148Z_local-ci_2a606ae`
