# 2026-11-11_235914Z_node-rust_1fef64c — Rust node self-training: first deliberate-fault run, 22 of 24 caught

- **Date (UTC) / duration:** 2026-11-11T23:59:14Z / not recorded
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 1fef64c / claude/project-thread-wray30
- **Area / components under test:** node-rust (other test)
- **Machine:** cloud container

## What was tested and why

The first run of the 24 deliberate faults against the Rust node's self-training tests, on the uncommitted working tree based on main 1fef64c (the product code later committed as ddfe28e, before the two tests that close the gaps were written). A fault that no test notices shows a gap in the tests.

## How it was run

Same runner as the later run 2026-11-12_001223Z_node-rust_a7228ca, in its first version: it ran the integration test targets selftrain, integration and unit (no --lib target existed yet) and printed an empty list of failing tests (the parser did not match cargo's --quiet output). The log lines 26-39 are git status output that the runner's shell command printed after it.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

22 of 24 faults made a test fail. Not caught: 'drain does not wait for the eval' and 'poll ignores abort'.

passed 22, failed 2, skipped not counted.

## Failures and analysis

Both survivors were test gaps, not product faults. drain: removing the eval from shutdown's wait changed nothing visible because drain then joins the eval thread anyway; it only matters when the eval itself hangs (for example in a slow GPU vendor tool), and no test made it hang. poll: on Linux the socket shutdown already wakes a blocked read, so the 100 ms look at the stop flag is only a backstop for platforms that do not wake it; no test used a connection that never wakes. Tests added: tests/integration.rs self_training_shutdown_gives_up_on_an_eval_stuck_in_a_slow_probe and src/abortable.rs a_read_that_never_wakes_still_ends_on_abort; in the next run all 24 were caught.

## Verdict: partial

partial: the product code passed its tests, but two faults went unnoticed, so the tests were incomplete at that point.

## How to reproduce

Check out commit `1fef64c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/bbze0r97e.output`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_235914Z_node-rust_1fef64c`
