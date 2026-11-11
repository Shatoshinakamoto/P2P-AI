# 2026-11-10_103720Z_sandbox_8d827b1 — Toolkit e2e on three sandbox OS images, first try

- **Date (UTC) / duration:** 2026-11-10T10:37:20Z / 363.0 s
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 8d827b1df354783a3d6f9653f0208d8330f7d5d0 / not recorded
- **Area / components under test:** sandbox (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

First run of the toolkit e2e per sandbox image (debian12, ubi9, ubuntu2604).

## How it was run

Windows PC, host Ollama, one compose project per image in turn.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T09:21:07Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

18/19 on each image; all toolkit checks passed.

passed 54, failed 3, skipped not counted; duration 363.0 s.

## Failures and analysis

'the gateway sees the model qwen2.5:14b' failed on all three: only qwen2.5-coder:7b was loaded in host Ollama, while the smoke expected 14b (test-setup fault in the model settings, fixed in the o2 run).

## Verdict: partial

Only the model-visibility check failed, for a setup reason.

## How to reproduce

Check out commit `8d827b1df354` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/os/os-clone.log`: log of the run
- `logs/os/os-debian12-e2e.log`: log of the run
- `logs/os/os-debian12-stack.log`: log of the run
- `logs/os/os-debian12-up.log`: log of the run
- `logs/os/os-done.txt`: log of the run
- `logs/os/os-env.log`: log of the run
- `logs/os/os-hash.txt`: log of the run
- `logs/os/os-pull.log`: log of the run
- `logs/os/os-sha.txt`: log of the run
- `logs/os/os-ubi9-e2e.log`: log of the run
- `logs/os/os-ubi9-stack.log`: log of the run
- `logs/os/os-ubi9-up.log`: log of the run
- `logs/os/os-ubuntu2604-e2e.log`: log of the run
- `logs/os/os-ubuntu2604-stack.log`: log of the run
- `logs/os/os-ubuntu2604-up.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 3 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-10_103720Z_sandbox_8d827b1`
