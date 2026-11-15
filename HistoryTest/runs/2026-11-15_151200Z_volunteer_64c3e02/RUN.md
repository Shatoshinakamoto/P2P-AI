# 2026-11-15_151200Z_volunteer_64c3e02 — Hardware profile: setup tests, guard, options list, Compose hardening, docs

- **Date (UTC) / duration:** 2026-11-15T15:12:00Z / 10.8 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** 64c3e02a1bbc8fb9dd8b6da17d0b1d9d4f481b3f / PR #493
- **Area / components under test:** volunteer (unit test)
- **Machine:** cloud container

## What was tested and why

setup.sh --hardware and --apply-ollama-settings (stub programs, Windows cases with stub PowerShell), GUARD_NUM_CTX in ollama-guard, the options list with the two new entries, Compose hardening of the volunteer stack with the new settings, and the earlier volunteer tests.

## How it was run

bash hwchk.sh (artifact). One hand mutation (restart while a model is loaded) was caught by test_apply_skips_restart_while_a_model_is_loaded before this run.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 47, failed 0, skipped 6 (tests); exit code 0; duration 10.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash hwchk.sh from the artifacts folder in a checkout of this commit

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/hwchk.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_151200Z_volunteer_64c3e02`
