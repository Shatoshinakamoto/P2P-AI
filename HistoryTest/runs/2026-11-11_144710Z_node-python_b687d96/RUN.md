# 2026-11-11_144710Z_node-python_b687d96 — Python node tests incl. sandbox run_job forwarding (fake runner on a Unix socket)

- **Date (UTC) / duration:** 2026-11-11T14:47:10Z / 66.8 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** b687d9684c967a30b87daad30535a7209d66d2c9 / local/runjob
- **Area / components under test:** node-python (unit test)
- **Machine:** cloud container

## What was tested and why

Full pytest suite of P2P-AI-Nodes/Python after adding run_job/cancel_run forwarding (tests/test_sandbox.py).

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 66.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `b687d9684c96` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_144710Z_node-python_b687d96`
