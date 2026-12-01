# 2026-12-01_003428Z_p3c-offers-sandbox_535e8b4 — ADR-037 P3c: offers.sandbox advert field (cloud)

- **Date (UTC) / duration:** 2026-12-01T00:34:28Z / 19.5 s
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 535e8b4f85a4750c2f5f1249519b81b19d103dac / claude/project-thread-1nk409 (PR 643)
- **Area / components under test:** p3c-offers-sandbox (unit test)
- **Machine:** cloud container

## What was tested and why

Shared advert vectors (offers verify + 5 refusals) in the protocol reference, Go gateway (build matches TS bytes, parser), Go/Python/TypeScript/Rust nodes; C++ not built (dependency downloads blocked)

## How it was run

bash p3c-tests.sh in the repository (Linux cloud container)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 27, failed 0, skipped 0 (packages); exit code 0; duration 19.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

run the steps in command.txt from the repository root

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_003428Z_p3c-offers-sandbox_535e8b4`
