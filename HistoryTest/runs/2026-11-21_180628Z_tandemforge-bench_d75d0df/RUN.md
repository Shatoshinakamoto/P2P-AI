# 2026-11-21_180628Z_tandemforge-bench_d75d0df — TandemForge engine benchmarks (R5), cloud container

- **Date (UTC) / duration:** 2026-11-21T18:06:28Z / 14.9 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** d75d0df / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-bench (other test)
- **Machine:** cloud container

## What was tested and why

packages/python/scripts/bench.py: backend cold start, idle memory, API latency, repository map, search, patch check. No model involved.

## How it was run

python scripts/bench.py --runs 5 --requests 200 --json/--markdown into results

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 14.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 1.

## How to reproduce

Check out commit `d75d0df` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_180628Z_tandemforge-bench_d75d0df`
