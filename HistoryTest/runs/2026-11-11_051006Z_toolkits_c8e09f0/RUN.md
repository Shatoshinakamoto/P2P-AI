# 2026-11-11_051006Z_toolkits_c8e09f0 — Tool-calling scorecard on qwen2.5 3b, coder 7b and 14b

- **Date (UTC) / duration:** 2026-11-11T05:10:06Z / 375.0 s
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** c8e09f0be859d036705455139afa51ff4ea38f89 / not recorded
- **Area / components under test:** toolkits (eval test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/toolcall_scorecard.py against host Ollama, 30 tasks per model, to measure how well small models call tools. Also a check whether Ollama returns tool_calls when format and tools are both set (sc-format.log).

## How it was run

Windows PC, host Ollama, bundle sc-full.bundle. One scorecard per model.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T09:17:36Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

qwen2.5:3b 20/30, qwen2.5-coder:7b 29/30 (23 calls written as text), qwen2.5:14b 28/30. With format plus tools Ollama returns JSON content and no tool_calls.

passed not counted, failed not counted, skipped not counted; duration 375.0 s.

## Failures and analysis

None of the harness. The scores are measurements, not pass/fail gates.

## Verdict: pass

Measurement run completed for every model.

## How to reproduce

Check out commit `c8e09f0be859` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/sc/sc-14b.log`: log of the run
- `logs/sc/sc-3b.log`: log of the run
- `logs/sc/sc-7b.log`: log of the run
- `logs/sc/sc-clone.log`: log of the run
- `logs/sc/sc-done.txt`: log of the run
- `logs/sc/sc-format.log`: log of the run
- `logs/sc/sc-pull.log`: log of the run
- `logs/sc/sc-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_051006Z_toolkits_c8e09f0`
