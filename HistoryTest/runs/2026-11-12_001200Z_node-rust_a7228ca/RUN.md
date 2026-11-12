# 2026-11-12_001200Z_node-rust_a7228ca — cargo audit of the Rust node's Cargo.lock (RustSec advisory database)

- **Date (UTC) / duration:** 2026-11-12T00:12:00Z / 0.9 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** a7228cac6a15e873d317a3389f397e629cd453b1 / claude/project-thread-wray30
- **Area / components under test:** node-rust (scan test)
- **Machine:** cloud container

## What was tested and why

Dependency check required by CLAUDE.md section 2 for the Rust node after the self-training port. The port adds no dependency; this confirms that the locked set (139 crates) has no RustSec advisory today.

## How it was run

cargo-audit 0.23.0 installed with cargo install --locked into the scratchpad (not part of the repository), cargo audit in P2P-AI-Nodes/Rust; it fetches the RustSec advisory database from GitHub at run time (1458 advisories loaded). Exit code 0 means no vulnerability was found; warnings (unmaintained or yanked crates) would be printed.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `a7228cac6a15` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_001200Z_node-rust_a7228ca`
