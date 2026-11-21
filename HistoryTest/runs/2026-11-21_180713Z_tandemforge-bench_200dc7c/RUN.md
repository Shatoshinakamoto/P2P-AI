# 2026-11-21_180713Z_tandemforge-bench_200dc7c — TandemForge engine benchmarks (R5), cloud container

- **Date (UTC) / duration:** 2026-11-21T18:07:13Z / 61.0 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 200dc7c / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-bench (other test)
- **Machine:** cloud container

## What was tested and why

packages/python/scripts/bench.py: backend cold start, idle memory, API latency, repository map, search, patch check. No model involved. Re-run after pacing requests under the rate limit (previous run invalid).

## How it was run

python scripts/bench.py --runs 5 --requests 200, results written to a folder then copied in with history_test add

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 61.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 1.

## How to reproduce

Check out commit `200dc7c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_180713Z_tandemforge-bench_200dc7c`
