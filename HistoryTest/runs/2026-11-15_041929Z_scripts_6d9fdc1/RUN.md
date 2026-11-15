# 2026-11-15_041929Z_scripts_6d9fdc1 — Unit tests: ollama_replay proxy, ollama_guard operator placement, cpu_bench llama.cpp mode

- **Date (UTC) / duration:** 2026-11-15T04:19:29Z / 11.0 s
- **Requested by / task or thread:** Speed up CPU model and test runs
- **Commit / branch / PR:** 6d9fdc196163560ae4f87eb877ecda97809432df / 487
- **Area / components under test:** scripts (unit test)
- **Machine:** cloud container

## What was tested and why

Ranks 4 to 7 of the CPU speed-up plan: the new record/replay proxy (record, replay, hybrid, misses, normalisation, refusals, file safety), the guard's operator-only num_gpu/num_thread, and cpu_bench's llama-server mode.

## How it was run

python3 -W error::ResourceWarning on scripts/test_ollama_replay.py, scripts/test_ollama_guard.py and scripts/test_cpu_bench.py in the cloud container (Python 3.13).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 23, failed 0, skipped 0; exit code 0; duration 11.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 scripts/test_ollama_replay.py; python3 scripts/test_ollama_guard.py; python3 scripts/test_cpu_bench.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_041929Z_scripts_6d9fdc1`
