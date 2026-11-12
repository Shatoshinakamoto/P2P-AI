# 2026-11-12_001223Z_node-rust_a7228ca — Rust node self-training: 24 deliberate faults, each must make a test fail

- **Date (UTC) / duration:** 2026-11-12T00:12:23Z / 247.2 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** a7228cac6a15e873d317a3389f397e629cd453b1 / claude/project-thread-wray30
- **Area / components under test:** node-rust (other test)
- **Machine:** cloud container

## What was tested and why

A check of the tests themselves: 24 faults are put into the Rust node's self-training code one at a time (gate removed, not-idle check removed, loaded check removed, abort a no-op, full probe never taken, own load ends the eval, budget not charged, unknown battery allowed, allowed_models ignored, idle fields sent when disabled, mid-run unload not checked, deadline never fires, real work or shutdown not seen on the poll, answer not capped, endless backend read, window sign accepted, peripheral battery counted, DISABLED mode ignored, drain not waiting for the eval, second eval admitted while busy, poll ignoring abort, enabled with no kind accepted, chunk terminator not checked). A fault that no test notices shows a gap. In the first run (same code, before two tests were added; not archived) 22 of 24 were caught; the two survivors got a test each (a connection that never wakes, src/abortable.rs; an eval stuck in its own idle probe, tests/integration.rs).

## How it was run

artifacts/rs_mutate.py: for each fault, replace one exact snippet in the source (the snippet must occur exactly once), run cargo test --quiet --lib --test selftrain --test integration --test unit, record caught (non-zero exit or compile error) or NOT CAUGHT, and restore the file in a finally block. Counts: passed = faults caught, failed = faults not caught.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

See logs/output.log: one line per fault.

passed 24, failed 0, skipped not counted; exit code 0; duration 247.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `a7228cac6a15` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/rs_mutate.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_001223Z_node-rust_a7228ca`
