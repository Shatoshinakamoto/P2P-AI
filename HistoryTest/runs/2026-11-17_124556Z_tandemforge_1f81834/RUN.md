# 2026-11-17_124556Z_tandemforge_1f81834 — TandemForge suite after syncing p2pnode 51d52b3 (tools_v1)

- **Date (UTC) / duration:** 2026-11-17T12:45:56Z / 124.6 s
- **Requested by / task or thread:** tandemforge-client-thread
- **Commit / branch / PR:** 1f81834 / TandemForge claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

TandemForge's Python suite with the vendored node at P2P-AI 51d52b3 and the new tools switch (find_node_binary, mcp_host, status workspace_tools); the vendored copy is checked first.

## How it was run

sync_p2pnode.py --check, then pytest in packages/python with the session venv; Node.js v22.23.4 present.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 124.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `1f81834` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_124556Z_tandemforge_1f81834`
