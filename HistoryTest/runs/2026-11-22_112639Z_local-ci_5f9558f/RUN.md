# 2026-11-22_112639Z_local-ci_5f9558f — New local-ci vscode-extension check steps on IDE PR #24 head

- **Date (UTC) / duration:** 2026-11-22T11:26:39Z / 8.1 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 5f9558f6f60e9a3656bc90bd0cf50b8ffd182679 (plus uncommitted changes) / IDE#24
- **Area / components under test:** local-ci (unit test)
- **Machine:** cloud container

## What was tested and why

Runs the steps of the new P2P-AI-IDE vscode-extension local-ci check (npm ci --ignore-scripts, npm run check, npm test) and the npm audit gate on IDE PR #24 at 3e5b42c, to prove the config works before the PC uses it

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 14, failed 0, skipped 0 (packages); exit code 0; duration 8.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `5f9558f6f60e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-22_112639Z_local-ci_5f9558f`
