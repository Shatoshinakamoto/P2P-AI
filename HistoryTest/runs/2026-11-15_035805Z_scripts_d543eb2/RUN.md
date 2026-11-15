# 2026-11-15_035805Z_scripts_d543eb2 — Unit tests of scripts/cpu_bench.py (CPU inference benchmark)

- **Date (UTC) / duration:** 2026-11-15T03:58:05Z / 0.7 s
- **Requested by / task or thread:** Speed up CPU model and test runs
- **Commit / branch / PR:** d543eb24684dd84ca2615875ee2c635d848528e0 / claude/project-thread-bzpfed
- **Area / components under test:** scripts (unit test)
- **Machine:** cloud container

## What was tested and why

The new benchmark tool's trust-boundary checks (loopback-only URL, allow-listed options, both option forms) with malicious inputs, and its full call sequence against a local fake Ollama.

## How it was run

python3 -W error::ResourceWarning scripts/test_cpu_bench.py in the cloud container (Python 3.13).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 0; exit code 0; duration 0.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 scripts/test_cpu_bench.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_035805Z_scripts_d543eb2`
