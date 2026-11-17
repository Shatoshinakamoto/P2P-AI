# 2026-11-17_063055Z_tandemforge_bfb41ca — TandemForge webview build with the new tab icon

- **Date (UTC) / duration:** 2026-11-17T06:30:55Z / 4.9 s
- **Requested by / task or thread:** Apply the new logo across all apps thread
- **Commit / branch / PR:** bfb41ca / TandemForge claude/project-thread-de9owl
- **Area / components under test:** tandemforge (build test)
- **Machine:** cloud container

## What was tested and why

vite build of TandemForge apps/desktop (TandemForge commit bfb41ca) after index.html switched its icon link from logo.svg to logo.png, to confirm the build resolves and emits the new tab icon

## How it was run

npm ci --ignore-scripts, then npx vite build (the type check and i18n steps of npm run build are not affected by an index.html icon change and were not run), Node v22.23.4

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 4.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd apps/desktop && npm ci --ignore-scripts && npx vite build && ls dist/assets | grep logo

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_063055Z_tandemforge_bfb41ca`
