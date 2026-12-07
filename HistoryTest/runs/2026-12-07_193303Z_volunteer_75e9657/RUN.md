# 2026-12-07_193303Z_volunteer_75e9657 — NR-18 setup options + options catalogue (re-run after setup-bundle.list refresh)

- **Date (UTC) / duration:** 2026-12-07T19:33:03Z / 2.9 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 75e9657a6ce516b980c94f18a762cad88a1e864b (plus uncommitted changes) / not recorded
- **Area / components under test:** volunteer (unit test)
- **Machine:** cloud container

## What was tested and why

Same as 2026-12-07_193250Z_volunteer_6c644e1, which failed only on the stale setup-bundle.list

## How it was run

python3 scripts/test_volunteer_join.py; volunteer_options.py check; pytest scripts/test_volunteer_options.py; setup_bundle.py check

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 15, failed 0, skipped 0 (tests); exit code 0; duration 2.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `75e9657a6ce5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_193303Z_volunteer_75e9657`
