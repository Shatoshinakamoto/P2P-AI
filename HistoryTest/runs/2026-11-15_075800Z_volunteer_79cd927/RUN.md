# 2026-11-15_075800Z_volunteer_79cd927 — setup.ps1 launcher tests on the PC, first run

- **Date (UTC) / duration:** 2026-11-15T07:58:00Z / not recorded
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** 79cd9277 / PR #493
- **Area / components under test:** volunteer (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

deploy/volunteer/setup.ps1 (new Windows launcher that runs setup.sh in Git Bash) under PowerShell 5.1 and 7: help, exit codes, one argument with a space, token options refused, WSL bash refused. No Docker used.

## How it was run

Files copied into D:/p2p-ai-ci/rs1 (extract of 3069a4a plus the uncommitted setup.ps1, test and setup.sh of the working tree on top of 79cd927); python -I scripts/test_volunteer_setup_ps1.py

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

4 of 5 tests passed in both shells; test_token_options_refused_before_bash failed.

passed 4, failed 1, skipped not counted.

## Failures and analysis

Real bug found: for --token=VALUE the launcher's refusal message echoed the whole argument, value included (CWE-532). Fixed by printing only the option name. The test's generator-based subTest helper also turned the failure into confusing GeneratorExit errors; replaced by plain loops.

## Verdict: fail

No reason recorded.

## How to reproduce

On Windows: python -I scripts/test_volunteer_setup_ps1.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rs1-ps1.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_075800Z_volunteer_79cd927`
