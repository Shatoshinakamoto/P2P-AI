# 2026-11-21_170402Z_node-cpp_ed416b1 — C++ node full suite with job log lines

- **Date (UTC) / duration:** 2026-11-21T17:04:02Z / 44.8 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** ed416b1cecab6d82d4437562d321da5de9a5b84a / not recorded
- **Area / components under test:** node-cpp (unit test)
- **Machine:** cloud container

## What was tested and why

Request attribution (NODE-SPEC 12): gateway_request_id in run_inference and job log lines in every node; shared job_log vectors

## How it was run

cloud build with dependencies cloned locally (FETCHCONTENT_SOURCE_DIR_*)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 44.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ed416b1cecab` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_170402Z_node-cpp_ed416b1`
