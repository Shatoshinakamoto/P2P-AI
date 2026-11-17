# 2026-11-17_062013Z_web_2901128 — Gateway website build picks up the logo icons

- **Date (UTC) / duration:** 2026-11-17T06:20:13Z / 4.8 s
- **Requested by / task or thread:** Apply the new logo across all apps thread
- **Commit / branch / PR:** 290112882e0451a737641c1258b56dbc33ec6cad / claude/project-thread-de9owl
- **Area / components under test:** web (build test)
- **Machine:** cloud container

## What was tested and why

next build of P2P-AI-Web/TypeScript with the new app-router icon files (favicon.ico, icon.png, apple-icon.png) to confirm Next.js accepts them and serves them as static routes

## How it was run

npm ci --ignore-scripts, then next build (Next 16.4.3 from the lockfile), Node v22.23.4, NEXT_TELEMETRY_DISABLED=1. The first build attempt compiled all routes (listing /icon.png and /apple-icon.png) then stopped with a Next.js SecurityFatalError upgrade notice; this run is the retry

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 4.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Web/TypeScript && npm ci --ignore-scripts && npx next build

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_062013Z_web_2901128`
