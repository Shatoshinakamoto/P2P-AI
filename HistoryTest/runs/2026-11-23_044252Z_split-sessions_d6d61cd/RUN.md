# 2026-11-23_044252Z_split-sessions_d6d61cd — Split session end to end on Linux CPU: gateway, p2pshard, head and tail, Qwen2.5-0.5B 12:24

- **Date (UTC) / duration:** 2026-11-23T04:42:52Z / not recorded
- **Requested by / task or thread:** split-sessions-S5
- **Commit / branch / PR:** d6d61cd2 / claude/project-thread-6ls8ie
- **Area / components under test:** split-sessions (e2e test)
- **Machine:** cloud container

## What was tested and why

The whole S5 path with real binaries: a client calls the Go gateway's /api/chat for a split model; the gateway signs a fresh single-use plan per request and calls p2pshard, which runs p2p_stage_head with it against a long-running p2p_stage_worker over mTLS. Also checks the refusal of an unsigned request and of a forged plan, the gateway's audit lines and that no prompt is logged.

## How it was run

Cloud container, Linux x86_64, CPU backend. Gateway and p2pshard built with Go 1.27 from this commit; stages from the cloud CPU build with llama.cpp. Model qwen2.5-0.5b-instruct-q4_0.gguf (sha256 7671c0c304e6ce5a7fc577bcb12aba01e2c155cc2efd29b2213c95b18edaf6ed), 24 layers, head [0,12), tail [12,24), 12 new tokens. Disposable CA, seeds and keys made by the script and deleted after.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

11 of 11 checks passed. Answer: 'Paris, the capital of France, is a city located in'. Tail load 2.0 s, answers 1.8 s and 2.1 s (both include the head's model load).

passed 11, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Build the four binaries, then run the command above (docs/commands/split-session-e2e.md).

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/e2e-output.log`: log of the run
- `logs/gateway.log`: log of the run
- `logs/p2pshard.log`: log of the run
- `logs/tail.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/results.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_044252Z_split-sessions_d6d61cd`
