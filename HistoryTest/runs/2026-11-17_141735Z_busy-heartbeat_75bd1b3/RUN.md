# 2026-11-17_141735Z_busy-heartbeat_75bd1b3 — AFTER the fix: python nodes, real Ollama qwen2.5:0.5b on CPU

- **Date (UTC) / duration:** 2026-11-17T14:17:35Z / 2110.1 s
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** 75bd1b3fd9c8413feebf7a42e1986231c8ec43b3 / claude/project-thread-s7n6l5
- **Area / components under test:** busy-heartbeat (e2e test)
- **Machine:** cloud container

## What was tested and why

Real-model check in the cloud: two python nodes share one real Ollama, 4 clients send 16 chats capped at 300 tokens (several seconds each on 4 CPU cores).

## How it was run

Ollama 0.40.16 on loopback (CPU only), qwen2.5:0.5b; python3 scripts/busy_heartbeat_e2e.py --node python --model qwen2.5:0.5b --requests 16. Not the PC's qwen2.5-coder:7b on GPU: the cloud has no GPU.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 2110.1 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `75bd1b3fd9c8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_141735Z_busy-heartbeat_75bd1b3`
