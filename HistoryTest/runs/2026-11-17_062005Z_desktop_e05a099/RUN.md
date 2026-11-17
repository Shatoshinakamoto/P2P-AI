# 2026-11-17_062005Z_desktop_e05a099 — Desktop app checks after the window-check fixes (Approve for waiting members, token count refresh)

- **Date (UTC) / duration:** 2026-11-17T06:20:05Z / 12.9 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** e05a099e7cc8dc94cc26a833f0ab91ee345910f7 / PR #533
- **Area / components under test:** desktop (e2e test)
- **Machine:** cloud container

## What was tested and why

Two Federation page fixes found by the PC window check. Typecheck, model/view tests, build and the 40-check UI smoke test, which now covers both fixes. The same smoke test against the old Insight.tsx failed both Federation checks (38 passed, 2 failed: the Approve button for a waiting public member never appeared), so the new assertions catch the bug.

## How it was run

app folder: npm test, npm run check, npm run build, node tests/ui-smoke.mjs

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 12.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Desktop/app && npm ci && npm test && npm run check && npm run build && node tests/ui-smoke.mjs

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_062005Z_desktop_e05a099`
