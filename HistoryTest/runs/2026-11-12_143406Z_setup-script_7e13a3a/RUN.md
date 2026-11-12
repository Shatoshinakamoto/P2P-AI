# 2026-11-12_143406Z_setup-script_7e13a3a — test_shell_regex_bounds.py under Git Bash (PC)

- **Date (UTC) / duration:** 2026-11-12T14:34:06Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 7e13a3a / not recorded
- **Area / components under test:** setup-script (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Unit test that bash regexes use no repetition bound over 255 and that the setup token rule works.

## How it was run

bash -c python3 -I scripts/test_shell_regex_bounds.py -v, PATH with python3 shim.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd22-7e13a3a` on 2026-11-12T14:34:06Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

1 passed (no bound over 255), 2 failed (SetupTokenRule.test_characters, test_lengths).

passed 1, failed 2, skipped not counted.

## Failures and analysis

Test setup fault on Windows: the test helper spawns plain bash, which resolves to the WSL launcher (System32 bash.exe) and fails with execvpe(/bin/bash): no such file. Not a fault in the setup.sh token rule. Fix: the test should use a BASH env var or locate Git Bash.

## Verdict: fail

Two checks could not run the shell on this PC.

## How to reproduce

Run the script in Git Bash with WSL bash first on PATH.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd22-regexbounds.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_143406Z_setup-script_7e13a3a`
