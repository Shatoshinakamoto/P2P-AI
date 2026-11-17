# 2026-11-17_085500Z_admin-gui_259cd1a — Admin script B-D on Windows, attempts 1-2: harness setup failures

- **Date (UTC) / duration:** 2026-11-17T08:55:00Z / not recorded
- **Requested by / task or thread:** Run admin checks, soak and real-model tests
- **Commit / branch / PR:** 259cd1a / claude/project-thread-pz0e6b
- **Area / components under test:** admin-gui (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

First two Windows attempts of scripts/admin_replicas_e2e.py.

## How it was run

adm1-run.cmd (259cd1a) and adm2-run.cmd (119d06e), --redis docker --rust --browser --python

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\adm\logs, logs2` on 2026-11-17T09:15:04Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

No check ran. adm1: the Redis container never answered PING (with --cap-drop ALL the image entrypoint's setpriv fails); fixed in 119d06e (--user 999:1000). adm2: the mock Ollama could not import cryptography in the run venv; fixed by installing cryptography==50.0.2 for adm3.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Harness only, see results.

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `259cd1a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/adm1-adm2-bcd-setup/adm1-bcd.txt`: log of the run
- `logs/adm1-adm2-bcd-setup/adm2-bcd.txt`: log of the run
- `logs/adm1-adm2-bcd-setup/adm2-mock-ollama.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_085500Z_admin-gui_259cd1a`
