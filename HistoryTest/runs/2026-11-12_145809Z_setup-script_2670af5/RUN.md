# 2026-11-12_145809Z_setup-script_2670af5 — test_shell_regex_bounds.py under Git Bash (PC, re-run of rd22)

- **Date (UTC) / duration:** 2026-11-12T14:58:09Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 2670af5 / not recorded
- **Area / components under test:** setup-script (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-run after #411 made the test use Git Bash, not the WSL launcher.

## How it was run

bash -c python3 -I scripts/test_shell_regex_bounds.py -v

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd23-2670af5` on 2026-11-12T14:58:09Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

3/3 passed, rc=0.

passed 3, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Run the script in Git Bash on Windows.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd23-regexbounds.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_145809Z_setup-script_2670af5`
