# 2026-11-22_015622Z_web_c4c9408 — Website unit suite incl. universal account sign-in

- **Date (UTC) / duration:** 2026-11-22T01:56:22Z / 18.0 s
- **Requested by / task or thread:** P2P-AI rank 4 A3 web sign-in
- **Commit / branch / PR:** c4c94084f6029491f03d5a241dee67cecf563d78 / claude/project-thread-2jylpu
- **Area / components under test:** web (unit test)
- **Machine:** cloud container

## What was tested and why

Full vitest unit suite of the website, with the new tests/unit/universal-accounts.test.ts (26 tests: settings allow-list, PKCE, state/replay, profile check, e-mail takeover refused, sealed refresh, single-flight rotation, 4xx ends sessions, 429 does not).

## How it was run

npx vitest run in P2P-AI-Web/TypeScript; fake account service on 127.0.0.1.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 18.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c4c94084f602` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-22_015622Z_web_c4c9408`
