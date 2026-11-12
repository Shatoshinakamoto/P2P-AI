# 2026-11-12_103200Z_volunteer-stack_7e4449a — V2 volunteer stack with real model via host Ollama on Windows (round rd11)

- **Date (UTC) / duration:** 2026-11-12T10:32:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 7e4449a / not recorded
- **Area / components under test:** volunteer-stack (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

setup.sh --host-ollama --models llama3.2:1b --linux base --dev-tools, then volunteer_stack_check.py --model llama3.2:1b --sandbox --wait 600.

## How it was run

Host Ollama on the RX 7900 XT, llama3.2:1b pulled via the HTTP API (success), Git Bash.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T10:58:49Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

setup.sh rc=1 with the same mkdir -m error as V1 (probe JSON never reached, so no exit 5 line). Check rc=2: setup files missing. Teardown only printed missing .env variables.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Same product fault as V1; nothing ran.

## Verdict: fail

blocked by the setup.sh Windows fault

## How to reproduce

Check out commit `7e4449a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/v2/rd11-pull.log`: log of the run
- `logs/v2/rd11-teardown.log`: log of the run
- `logs/v2/rd11-v2-check.log`: log of the run
- `logs/v2/rd11-v2-setup.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_103200Z_volunteer-stack_7e4449a`
