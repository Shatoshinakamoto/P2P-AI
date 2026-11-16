# 2026-11-15_190515Z_node-typescript_183eb73 — TypeScript node suite (Node v24.21.0) with the in-flight lookup fix

- **Date (UTC) / duration:** 2026-11-15T19:05:15Z / 25.2 s
- **Requested by / task or thread:** Backend breaker in the TypeScript, Rust and C++ nodes (enterprise-release thread)
- **Commit / branch / PR:** 183eb73bbcb294513509fcfeefcd19087286361e / local/breaker-ts-rust-cpp
- **Area / components under test:** node-typescript (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

npm test on this commit: an opening breaker also fails requests still resolving the backend name; test/backend_breaker.test.ts has 8 tests.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 25.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `183eb73bbcb2` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_190515Z_node-typescript_183eb73`
