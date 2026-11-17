# 2026-11-17_084353Z_node-python_24eb9fd — Python node delta_v1 on a real Go gateway

- **Date (UTC) / duration:** 2026-11-17T08:43:53Z / 6.8 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 24eb9fd5 / claude/project-thread-c44h2m
- **Area / components under test:** node-python (e2e test)
- **Machine:** cloud container

## What was tested and why

The Python node (the one TandemForge embeds) takes a project copy from the real Go gateway, the copy is edited on disk, and sync/delta brings the edit, the new file and the deletion back as a new version; a second delta is unchanged.

## How it was run

scripts/python_node_delta_e2e.py (Go gateway built from this commit, python3 -m p2pnode, test-only mock Ollama)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 6.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `24eb9fd5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084353Z_node-python_24eb9fd`
