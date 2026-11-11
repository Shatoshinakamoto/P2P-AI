# 2026-11-11_194614Z_node-typescript_2d18b56 — TypeScript node tests incl. idle-time self-training (shared self_training vectors, eval_job worker)

- **Date (UTC) / duration:** 2026-11-11T19:46:14Z / 12.8 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 2d18b5658579dcc718485d2e548b042821ba6d2e / claude/project-thread-wray30
- **Area / components under test:** node-typescript (unit test)
- **Machine:** cloud container

## What was tested and why

Whole TypeScript node test suite after adding the self_training block, the idle detector, the idle-work gate and the eval_job worker (ADR-023 slice S2b, part 2). test/selftrain.test.ts (39 tests) runs the 238 shared self_training cases from spec/vectors.json and drives the node against mock gateway and mock Ollama servers, including preemption by a real job, a lost idle condition, the per-task deadline and shutdown.

## How it was run

npm test (tsc, then node --test) with Node.js 22.23.4 and TypeScript 5.9.3 from npm ci, Linux container. No real model: Ollama is the in-process mock. The 4 skipped tests are older ones that need a real Ollama or Windows.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 257, failed 0, skipped 4; exit code 0; duration 12.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2d18b5658579` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_194614Z_node-typescript_2d18b56`
