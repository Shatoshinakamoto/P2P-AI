# 2026-11-23_031734Z_desktop_32f7a22 — Desktop view tests, typecheck, build and UI smoke with the Account page

- **Date (UTC) / duration:** 2026-11-23T03:17:34Z / 21.3 s
- **Requested by / task or thread:** P2P-AI rank 4 A3 desktop sign-in
- **Commit / branch / PR:** 32f7a22455f9962283a836495732aae33210846a / claude/project-thread-2jylpu
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

node --test view/model tests (incl. Account page in every role), tsc, vite build, and the headless UI smoke (72 checks in light and dark) with a mocked IPC: Account sign-in, profile name with markup stays text, one-time password change clears fields, sessions End, Use for my gateway, Check my gateway, sign-out, no token over IPC, no CSP violations.

## How it was run

npm test && npx tsc --noEmit && npm run build && node tests/ui-smoke.mjs <shots>

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 21.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `32f7a22455f9` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_031734Z_desktop_32f7a22`
