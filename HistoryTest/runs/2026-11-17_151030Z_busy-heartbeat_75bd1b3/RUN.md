# 2026-11-17_151030Z_busy-heartbeat_75bd1b3 — AFTER the fix: python nodes, real Ollama qwen2.5:0.5b on CPU (re-run)

- **Date (UTC) / duration:** 2026-11-17T15:10:30Z / 84.8 s
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** 75bd1b3fd9c8413feebf7a42e1986231c8ec43b3 (plus uncommitted changes) / claude/project-thread-s7n6l5
- **Area / components under test:** busy-heartbeat (e2e test)
- **Machine:** cloud container

## What was tested and why

Real-model check in the cloud: two python nodes share one real Ollama, 2 clients (the PC runs' concurrency) send 10 chats capped at 300 tokens. Re-run of the invalid 2026-11-17_141735Z run after an Ollama restart.

## How it was run

Ollama 0.40.16 on loopback (CPU only, restarted and checked with one chat first), qwen2.5:0.5b; python3 scripts/busy_heartbeat_e2e.py --node python --model qwen2.5:0.5b --clients 2 --requests 10. Not the PC's qwen2.5-coder:7b on GPU: the cloud has no GPU.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 84.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `75bd1b3fd9c8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_151030Z_busy-heartbeat_75bd1b3`
