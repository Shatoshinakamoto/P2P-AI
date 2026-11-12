# 2026-11-12_115500Z_volunteer-stack_f4f4db1-2 — V2 volunteer stack with a real model via host Ollama on Windows (round rd15)

- **Date (UTC) / duration:** 2026-11-12T11:55:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** f4f4db18 / 385
- **Area / components under test:** volunteer-stack (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

setup.sh --host-ollama --models llama3.2:1b --linux base --dev-tools, then volunteer_stack_check.py --model llama3.2:1b --sandbox --wait 600.

## How it was run

Host Ollama on the RX 7900 XT, llama3.2:1b pulled, Git Bash.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T12:21:37Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

setup.sh exit 0, probes isolated (JSON ok: true, 20 checks, 0 failed for gw_internal); gateway, guard and sandbox healthy, node up. volunteer_stack_check.py: 7/7, chat completion 2687 ms in attempt 1, code job as sandbox user, no network. Teardown rc=0.

passed 7, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

all checks passed with a real model

## How to reproduce

Check out commit `f4f4db18` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/v2/rd15-pull.log`: log of the run
- `logs/v2/rd15-teardown.log`: log of the run
- `logs/v2/rd15-v2-check.log`: log of the run
- `logs/v2/rd15-v2-gateway.log`: log of the run
- `logs/v2/rd15-v2-p2p-node.log`: log of the run
- `logs/v2/rd15-v2-ps.log`: log of the run
- `logs/v2/rd15-v2-sandbox.log`: log of the run
- `logs/v2/rd15-v2-setup.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_115500Z_volunteer-stack_f4f4db1-2`
