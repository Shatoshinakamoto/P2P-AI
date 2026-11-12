# 2026-11-12_022339Z_web_ddf22cc — Web app: type check and lint after the share_experience checkbox

- **Date (UTC) / duration:** 2026-11-12T02:23:39Z / 3.7 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** ddf22cc8879650197d4baf55eebb8f5d0f3dc078 / not recorded
- **Area / components under test:** web (build test)
- **Machine:** cloud container

## What was tested and why

tsc --noEmit for the whole web app and eslint on the Experimental page after the share_experience checkbox was added.

## How it was run

npm ci --ignore-scripts in P2P-AI-Web/TypeScript (locked versions), then node_modules/.bin/tsc --noEmit -p . and eslint on the page, cloud runner.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 3.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ddf22cc88796` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_022339Z_web_ddf22cc`
