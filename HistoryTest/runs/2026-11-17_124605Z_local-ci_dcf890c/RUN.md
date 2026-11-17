# 2026-11-17_124605Z_local-ci_dcf890c — local_ci.py tests after the PC-pass fixes (if_file, opt-in cargo target, missing requirements)

- **Date (UTC) / duration:** 2026-11-17T12:46:05Z / 16.9 s
- **Requested by / task or thread:** Restore automatic checks without Actions minutes
- **Commit / branch / PR:** dcf890cc95348aca561cacfd1c27daf684e148a1 / not recorded
- **Area / components under test:** local-ci (unit test)
- **Machine:** cloud container

## What was tested and why

24 tests incl. new if_file / shared_cargo_target validation and end-to-end skips.

## How it was run

python3 -I -m unittest discover -s scripts -p test_local_ci.py -v

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 24, failed 0, skipped 0 (tests); exit code 0; duration 16.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `dcf890cc9534` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_124605Z_local-ci_dcf890c`
