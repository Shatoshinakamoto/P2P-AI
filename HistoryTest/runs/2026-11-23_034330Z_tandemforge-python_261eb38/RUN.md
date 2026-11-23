# 2026-11-23_034330Z_tandemforge-python_261eb38 — TandemForge Python tests after the p2pnode sync to c78b9fd and the serve_master switch

- **Date (UTC) / duration:** 2026-11-23T03:43:30Z / 124.3 s
- **Requested by / task or thread:** Finish TandemForge and IDE thread
- **Commit / branch / PR:** 261eb38 / TandemForge PR 172
- **Area / components under test:** tandemforge-python (unit test)
- **Machine:** cloud container

## What was tested and why

Full backend suite after syncing the vendored P2P-AI node (UPSTREAM.json check included) and adding the master gateway opt-out setting (new test: saved off reaches the node config; old settings keep the default).

## How it was run

pytest from packages/python with the TandemForge venv.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 124.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `261eb38` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_034330Z_tandemforge-python_261eb38`
