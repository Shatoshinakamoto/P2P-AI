# 2026-11-17_084518Z_local-ci_c32d57f — local_ci.py tests after CA/proxy env and dry-run state fix

- **Date (UTC) / duration:** 2026-11-17T08:45:18Z / 9.3 s
- **Requested by / task or thread:** Restore automatic checks without Actions minutes
- **Commit / branch / PR:** c32d57f05533bf03e0d10eb8d9d352bfcf08069b (plus uncommitted changes) / not recorded
- **Area / components under test:** local-ci (unit test)
- **Machine:** cloud container

## What was tested and why

Same suite as the 084148Z run plus: trust-store/proxy vars kept, dry run records no state.

## How it was run

python3 -I -m unittest discover -s scripts -p test_local_ci.py -v

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 23, failed 0, skipped 0 (tests); exit code 0; duration 9.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c32d57f05533` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084518Z_local-ci_c32d57f`
