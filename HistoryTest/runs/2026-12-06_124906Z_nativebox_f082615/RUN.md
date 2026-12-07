# 2026-12-06_124906Z_nativebox_f082615 — p2p-nativebox Rust unit tests on Linux

- **Date (UTC) / duration:** 2026-12-06T12:49:06Z / 0.2 s
- **Requested by / task or thread:** native sandbox build thread (NB1-NB4)
- **Commit / branch / PR:** f0826153835d883efec9107ba2e87bdda2e102e4 / claude/project-thread-tzb64y
- **Area / components under test:** nativebox (unit test)
- **Machine:** cloud container

## What was tested and why

Contract parsing, argv quoting, Linux spec and probe unit tests of the p2p-nativebox helper.

## How it was run

cargo test --locked in P2P-AI-Nodes/nativebox (cloud, root; the Linux confinement itself is exercised by the Go native tests and the e2e as non-root).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/nativebox && cargo test --locked

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_124906Z_nativebox_f082615`
