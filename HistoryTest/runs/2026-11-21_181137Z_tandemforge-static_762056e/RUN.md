# 2026-11-21_181137Z_tandemforge-static_762056e — TandemForge static checks for R3 and R5

- **Date (UTC) / duration:** 2026-11-21T18:11:37Z / 15.9 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 762056e / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-static (scan test)
- **Machine:** cloud container

## What was tested and why

TypeScript type check, ESLint (errors), ruff, and the npm audit gate (shipped deps strict; dev exceptions dated) after R3 and R5, including the new axe-core dev dependency.

## How it was run

bash tf-static.sh from the repository root (script in projects/input)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All pass. ESLint has 288 warnings and no errors (unchanged from before). The npm gate notes that the dated picomatch exception is no longer needed.

passed 3, failed 0, skipped 0 (packages); exit code 0; duration 15.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `762056e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/tf-static.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_181137Z_tandemforge-static_762056e`
