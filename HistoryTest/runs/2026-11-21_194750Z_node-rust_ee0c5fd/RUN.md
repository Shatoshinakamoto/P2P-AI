# 2026-11-21_194750Z_node-rust_ee0c5fd — Rust node full suite with the bounded status reads

- **Date (UTC) / duration:** 2026-11-21T19:47:50Z / 25.9 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** ee0c5fdc783d2ebfdc9ad7d5d4633cb48e5a09a1 / not recorded
- **Area / components under test:** node-rust (unit test)
- **Machine:** cloud container

## What was tested and why

Full cargo test of the Rust node after porting the bounded Ollama status reads (NODE-SPEC 2 Heartbeats while busy)

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 25.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ee0c5fdc783d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_194750Z_node-rust_ee0c5fd`
