# 2026-11-15_075900Z_volunteer_79cd927 — setup.ps1 launcher tests on the PC after the token-echo fix

- **Date (UTC) / duration:** 2026-11-15T07:59:00Z / not recorded
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** 79cd9277 / PR #493
- **Area / components under test:** volunteer (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Same tests as the run before, after the launcher stopped echoing --token=VALUE.

## How it was run

Fixed setup.ps1 (sha256 5d145efc...) and test (5c829215...) copied to the PC and their hashes checked there before running; python -I scripts/test_volunteer_setup_ps1.py under powershell.exe 5.1 and pwsh.exe 7.7.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

5 of 5 tests passed, each in both shells: --help comes from setup.sh, exit codes 2 and 1 pass through, a value with a space stays one argument, --token/--enroll-token/--token=[REDACTED:secret] refused with exit 2 and the value never printed, P2P_BASH pointing at the WSL launcher refused with exit 3.

passed 5, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

On Windows: python -I scripts/test_volunteer_setup_ps1.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rs1-ps1b.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_075900Z_volunteer_79cd927`
