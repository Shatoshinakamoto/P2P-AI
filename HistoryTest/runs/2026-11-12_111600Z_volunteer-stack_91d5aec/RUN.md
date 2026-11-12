# 2026-11-12_111600Z_volunteer-stack_91d5aec — V2 volunteer stack with real model via host Ollama on Windows (round rd13)

- **Date (UTC) / duration:** 2026-11-12T11:16:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 91d5aec / not recorded
- **Area / components under test:** volunteer-stack (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

setup.sh --host-ollama --models llama3.2:1b --linux base --dev-tools, then volunteer_stack_check.py --model llama3.2:1b --sandbox --wait 600.

## How it was run

Host Ollama on the RX 7900 XT (llama3.2:1b pulled), Git Bash.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T11:32:53Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

setup.sh exit 4 (not 5): gateway unhealthy, sandbox and node restarting; the guard was healthy. No probe JSON with ok:false was printed. volunteer_stack_check.py: 0/5, ConnectionRefused. Teardown rc=0.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Same fault as V1; no real-model check ran.

## Verdict: fail

stack unhealthy on Windows, cause under diagnosis

## How to reproduce

Check out commit `91d5aec` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/v2/rd13-pull.log`: log of the run
- `logs/v2/rd13-teardown.log`: log of the run
- `logs/v2/rd13-v2-check.log`: log of the run
- `logs/v2/rd13-v2-ps.log`: log of the run
- `logs/v2/rd13-v2-setup.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_111600Z_volunteer-stack_91d5aec`
