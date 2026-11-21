# 2026-11-21_195848Z_tandemforge-a11y_61646df — Accessibility audit of every page after R2

- **Date (UTC) / duration:** 2026-11-21T19:58:48Z / 79.7 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 61646df / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-a11y (scan test)
- **Machine:** cloud container

## What was tested and why

Full audit (17 pages x 2 themes) after R2 and the primary-button hover fix.

## How it was run

Backend on 127.0.0.1:8799 run by an ordinary (non-root) user so the sandbox self-test can pass, built UI, in-memory database, demo seed, temporary P2P-AI node folder, model warm-up off. node scripts/a11y.mjs.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 34, failed 0, skipped 0 (packages); exit code 0; duration 79.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `61646df` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_195848Z_tandemforge-a11y_61646df`
