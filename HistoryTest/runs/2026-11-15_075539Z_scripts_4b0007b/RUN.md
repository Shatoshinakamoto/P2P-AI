# 2026-11-15_075539Z_scripts_4b0007b — Pre-merge check of PR 487 on main 4daabc9: unit tests, gateway go test, compose config

- **Date (UTC) / duration:** 2026-11-15T07:55:39Z / 11.9 s
- **Requested by / task or thread:** Speed up CPU model and test runs
- **Commit / branch / PR:** 4b0007b1c569aadf1dc8bc85bd7e2f2231290c74 / 487
- **Area / components under test:** scripts (unit test)
- **Machine:** cloud container

## What was tested and why

Before merging PR 487, check its Python tools, the Go gateway (changed on main) and the compose overlays after merging main 4daabc9.

## How it was run

scripts/test_cpu_bench.py, test_ollama_replay.py, test_ollama_guard.py; go vet + go test ./internal/gateway/; docker compose config -q for compose.ollama.yml and compose.host-ollama.yml each with compose.replay.yml.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 23, failed 0, skipped 0 (tests); exit code 0; duration 11.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `4b0007b1c569` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_075539Z_scripts_4b0007b`
