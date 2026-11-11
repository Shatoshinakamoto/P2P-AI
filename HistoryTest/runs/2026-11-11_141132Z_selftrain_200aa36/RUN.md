# 2026-11-11_141132Z_selftrain_200aa36 — Idle evaluation jobs end to end: real Go gateway with real Go node, native processes

- **Date (UTC) / duration:** 2026-11-11T14:11:32Z / 72.2 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 200aa36d5f3d40d6f332852381c5ada2027f047f / claude/project-thread-wray30
- **Area / components under test:** selftrain (e2e test)
- **Machine:** cloud container

## What was tested and why

The gateway half and the node half of idle evaluation jobs are unit-tested against stand-ins of each other. This run starts the two real binaries built from the commit, with the test-only mock Ollama, and checks the whole path: opt-in, settling, one signed eval_job, eight generations, grading, one score row, the interval, the admin pause switch.

## How it was run

python3 scripts/selftrain_e2e.py (docs/commands/selftrain-e2e.md): builds both binaries, loopback only, ephemeral ports, per-run keys, node idle_after_s 60. The mock echoes the prompt, so the expected score is 0 of 8 (1 or 2 by coincidence): the run proves wiring and counts, not model quality. No Docker, no real model, no Windows.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 18, failed 0, skipped not counted; exit code 0; duration 72.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 scripts/selftrain_e2e.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_141132Z_selftrain_200aa36`
