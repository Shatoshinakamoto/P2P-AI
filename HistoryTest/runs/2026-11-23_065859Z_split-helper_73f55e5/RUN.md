# 2026-11-23_065859Z_split-helper_73f55e5 — p2psplit helper end to end, native mode, Qwen2.5-0.5B split 12:24 on CPU

- **Date (UTC) / duration:** 2026-11-23T06:58:59Z / not recorded
- **Requested by / task or thread:** split sessions S5 thread
- **Commit / branch / PR:** 73f55e5a / claude/project-thread-6ls8ie
- **Area / components under test:** split-helper (e2e test)
- **Machine:** cloud container

## What was tested and why

The desktop app's split model path: p2psplit init then p2psplit run start the tail stage and the p2pshard head node, which registers with a real Go gateway that signs a plan per request.

## How it was run

scripts/split_helper_e2e.py native with cloud-built binaries (Linux, CPU backend), Qwen2.5-0.5B-Instruct Q4_0, host.docker.internal mapped to 127.0.0.1.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

9 of 9 checks. init 1.6 s, ready 3.5 s, answers 2.2 s and 2.0 s; streamed and non-streamed answers match ('Paris, the capital of France, is a city located in').

passed 9, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

All checks passed.

## How to reproduce

python3 scripts/split_helper_e2e.py native --bin <stage bin dir> --model <gguf> --out <dir>

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/helper-out2.log`: log of the run
- `logs/helper-out2/gateway.log`: log of the run
- `logs/helper-out2/p2pshard.log`: log of the run
- `logs/helper-out2/p2psplit.log`: log of the run
- `logs/helper-out2/results.json`: log of the run
- `logs/helper-out2/tail.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/results.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_065859Z_split-helper_73f55e5`
