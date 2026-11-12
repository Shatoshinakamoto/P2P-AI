# 2026-11-12_101500Z_volunteer-stack_0c4d733 — Isolation probe and host-only Ollama guard unit tests

- **Date (UTC) / duration:** 2026-11-12T10:15:00Z / 4.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 0c4d7338b3da3a683b8439b0b9dabe87180825ba / claude/project-thread-zbymsc
- **Area / components under test:** volunteer-stack (unit test)
- **Machine:** cloud container

## What was tested and why

deploy/volunteer/isolation_probe.py (target validation, route parsing, verdicts, the bridge-address host gap and named peers) and deploy/ollama_guard.py (GUARD_HOST_ONLY defaults to 1 and refuses a non-host upstream, plus the existing forwarding rules).

## How it was run

python3 -m unittest of scripts/test_isolation_probe.py and scripts/test_ollama_guard.py with Python 3.13.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 17, failed 0, skipped 0 (tests); exit code 0; duration 4.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `0c4d7338b3da` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_101500Z_volunteer-stack_0c4d733`
