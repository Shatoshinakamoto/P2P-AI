# 2026-11-23_082354Z_split-helper_4e1fb82 — Helper e2e with the resident head, native, Qwen2.5-0.5B on CPU

- **Date (UTC) / duration:** 2026-11-23T08:23:54Z / not recorded
- **Requested by / task or thread:** resident split head follow-up
- **Commit / branch / PR:** 4e1fb826 / claude/project-thread-6ls8ie
- **Area / components under test:** split-helper (e2e test)
- **Machine:** cloud container

## What was tested and why

p2psplit run with p2pshard head.mode resident and head.layers preloaded: the head loads once before registering and serves both answers.

## How it was run

Cloud Linux CPU build of the stage programs, Go p2psplit, p2pshard and gateway from this commit; host.docker.internal mapped to 127.0.0.1.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

10 of 10 checks, including the new one (one 'resident head ready' line, loaded before registration). Ready 5.0 s, answers 0.4 s and 0.4 s (2.2 s and 2.0 s with a per-request head in run 2026-11-23_065859Z_split-helper_73f55e5). Same greedy text: 'Paris, the capital of France, is a city located in'.

passed 10, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

All checks passed.

## How to reproduce

docs/commands/split-helper-e2e.md, native mode

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/helper-out3.log`: log of the run
- `logs/helper-out3/gateway.log`: log of the run
- `logs/helper-out3/p2pshard.log`: log of the run
- `logs/helper-out3/p2psplit.log`: log of the run
- `logs/helper-out3/results.json`: log of the run
- `logs/helper-out3/tail.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/results.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_082354Z_split-helper_4e1fb82`
