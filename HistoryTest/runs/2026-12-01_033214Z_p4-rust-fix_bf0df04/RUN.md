# 2026-12-01_033214Z_p4-rust-fix_bf0df04 — Rust node compiles again after the P4 compat edit

- **Date (UTC) / duration:** 2026-12-01T03:32:14Z / not recorded
- **Requested by / task or thread:** ADR-037 P4 desktop config + gateway sandbox thread
- **Commit / branch / PR:** bf0df04f / 644
- **Area / components under test:** p4-rust-fix (unit test)
- **Machine:** cloud container

## What was tested and why

Fix for the PC local-ci compile error in the deprecated Rust node (FIELDS array size).

## How it was run

cargo test (full Rust node suite) and pytest tests/test_discovery.py for the Python node, in the cloud container. The C++ node could not be configured here (FetchContent download blocked), its FIELDS array is unsized.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Rust node: all suites ok (14 result lines, 0 failed). Python discovery: 39 passed.

passed not counted, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `bf0df04f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rust-fix.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_033214Z_p4-rust-fix_bf0df04`
