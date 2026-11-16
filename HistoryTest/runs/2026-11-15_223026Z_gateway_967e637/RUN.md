# 2026-11-15_223026Z_gateway_967e637 — Go gateway suite (go1.27.3) with the fading slow-start penalty

- **Date (UTC) / duration:** 2026-11-15T22:30:26Z / 111.0 s
- **Requested by / task or thread:** Link delay and loss chaos run (enterprise-release thread)
- **Commit / branch / PR:** 967e637acb58a02ec9e881a9aa32eeff52404070 / local/latency-decay
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

go test ./... on this commit: a node's start-latency penalty fades with a 10 s half-life while it gets no new sample (TestSchedulerSlowStartFadesWithoutNewSamples, TestEffectiveStart).

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 111.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `967e637acb58` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_223026Z_gateway_967e637`
