# 2026-11-17_090328Z_web_db23e15 — Web browser suite: no style attributes, no CSP violations, Next.js 16.4.6

- **Date (UTC) / duration:** 2026-11-17T09:03:28Z / 31.3 s
- **Requested by / task or thread:** Sweep open security to-dos
- **Commit / branch / PR:** db23e15007d3ac77200ecd8f787c9cc1ac76648e / claude/project-thread-1x3ij1
- **Area / components under test:** web (e2e test)
- **Machine:** cloud container

## What was tested and why

Full Playwright smoke suite on the production build, plus the new test that signs in and opens 7 pages with bars: no CSP violation, no style= in the server HTML, the welcome bar is an SVG rect.

## How it was run

npm run build; npx playwright test -c pw-cloud.config.ts (project config plus launchOptions.executablePath=/opt/pw-browsers/chromium, because the pinned Playwright's browser build differs; config in artifacts/)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 31.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `db23e15007d3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/pw-cloud.config.ts`: other evidence
- `artifacts/usage.png`: other evidence
- `artifacts/welcome.png`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_090328Z_web_db23e15`
