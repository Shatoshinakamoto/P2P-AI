# 2026-11-12_010435Z_selftrain_11ae2e5 — Idle evaluation jobs, Go gateway with the C++ node, native

- **Date (UTC) / duration:** 2026-11-12T01:04:35Z / 79.8 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 11ae2e5ecf55eab7f96f44166c445b7afeee9810 / not recorded
- **Area / components under test:** selftrain (e2e test)
- **Machine:** cloud container

## What was tested and why

The whole idle-eval path with the real C++ node: it opts in and reports idle, the Go gateway sends one signed eval_job, the node runs eight generations against the mock Ollama, the gateway grades them and stores one score row, the admin pause switch works.

## How it was run

scripts/selftrain_e2e.py --node cpp --cpp-bin with the node binary built from this commit (Debug, dependencies from local copies checked against the pins, because the cloud cannot download the GitHub archives); the Go gateway is built by the script. Everything on 127.0.0.1, per-run keys in a 0700 temp folder.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 79.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 scripts/selftrain_e2e.py --node cpp (or --cpp-bin with your own build)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_010435Z_selftrain_11ae2e5`
