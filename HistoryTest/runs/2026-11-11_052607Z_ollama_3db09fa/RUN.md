# 2026-11-11_052607Z_ollama_3db09fa — Model picker detects the AMD GPUs on Windows

- **Date (UTC) / duration:** 2026-11-11T05:26:07Z / 1.0 s
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 3db09fa67fba57a411aa818d28d4f007b9183a59 / not recorded
- **Area / components under test:** ollama (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

The model picker's hardware detection on Windows (registry Video key) and its plan for Docker and for host Ollama.

## How it was run

Windows PC, bundle dt-full.bundle; picker run in plan mode and with --host-ollama; registry query saved.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T09:17:36Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Both AMD cards found (RX 7900 XT 20 GB, RX 580 8 GB), marked not usable in Docker; host mode plans for 20 GB GPU.

passed not counted, failed not counted, skipped not counted; duration 1.0 s.

## Failures and analysis

None.

## Verdict: pass

Detection and plans as expected.

## How to reproduce

Check out commit `3db09fa67fba` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dt/dt-clone.log`: log of the run
- `logs/dt/dt-done.txt`: log of the run
- `logs/dt/dt-host.txt`: log of the run
- `logs/dt/dt-plan.txt`: log of the run
- `logs/dt/dt-reg.txt`: log of the run
- `logs/dt/dt-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_052607Z_ollama_3db09fa`
