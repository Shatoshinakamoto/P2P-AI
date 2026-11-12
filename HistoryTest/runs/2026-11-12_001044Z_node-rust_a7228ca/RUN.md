# 2026-11-12_001044Z_node-rust_a7228ca — Rust node tests incl. idle-time self-training (shared self_training vectors, eval_job worker, stoppable client)

- **Date (UTC) / duration:** 2026-11-12T00:10:44Z / 11.2 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** a7228cac6a15e873d317a3389f397e629cd453b1 / claude/project-thread-wray30
- **Area / components under test:** node-rust (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Rust node test suite after adding the self_training block, the idle detector, the idle-work gate, the eval_job worker and the stoppable HTTP client (ADR-023 slice S2b, part 3), on the merge of main into the branch. tests/selftrain.rs (26 tests) runs the 238 shared self_training cases from spec/vectors.json and the stoppable client against raw local servers; 18 tests in tests/integration.rs drive the node against the mock gateway and mock Ollama (preemption, lost idle condition, own load, unloaded model, deadline, backend faults, shutdown incl. an eval stuck in its own probe); 2 tests in src/abortable.rs cover a read that never wakes.

## How it was run

cargo test --locked with cargo 1.97.0 on Linux x86_64; counts summed from the nine 'test result' lines (142 passed, 0 failed, 0 ignored). No real model: Ollama is the in-process mock; the real-Ollama test runs only with P2P_REAL_OLLAMA=1 and passes trivially without it.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 142, failed 0, skipped 0; exit code 0; duration 11.2 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_001044Z_node-rust_a7228ca`
