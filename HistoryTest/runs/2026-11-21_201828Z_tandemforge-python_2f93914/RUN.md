# 2026-11-21_201828Z_tandemforge-python_2f93914 — TandemForge Python suite with R1a cluster graph

- **Date (UTC) / duration:** 2026-11-21T20:18:28Z / 122.3 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 2f93914 / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-python (unit test)
- **Machine:** cloud container

## What was tested and why

Whole backend suite after adding cluster_graph.py and the graph routes (19 new tests: allow-list cleaning, every validation rule, settings sync, API save/409/400/404).

## How it was run

pytest in packages/python (Python 3.13 venv).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 122.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2f93914` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_201828Z_tandemforge-python_2f93914`
