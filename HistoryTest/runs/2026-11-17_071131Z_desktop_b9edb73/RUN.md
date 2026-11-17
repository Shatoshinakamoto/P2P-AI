# 2026-11-17_071131Z_desktop_b9edb73 — Desktop app: Models and Activity pages (core, shell, view tests, UI smoke)

- **Date (UTC) / duration:** 2026-11-17T07:11:31Z / 15.2 s
- **Requested by / task or thread:** desktop admin port thread, R3 Models and Activity
- **Commit / branch / PR:** b9edb7333f78f05fb25cddbf37dde7a10ce06e1f / claude/project-thread-1y6zcp
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

The R3 Node pages: Models (node status, Ollama tags and ps through the node container) and Activity (the node's new /activity list). Core unit tests for the fixed probe URLs, the .env address allow-list and the bounded, cleaned parsers; shell fmt and clippy; view unit tests; the Playwright UI smoke with mocked IPC, including hostile names, paths and codes kept as text, the refused/failed filter, and a gateway-only computer asking no node.

## How it was run

core: cargo fmt --check, clippy -D warnings, cargo test; app/src-tauri: cargo fmt --check, clippy -D warnings; app: tsc --noEmit, npm test, vite build, npm run ui-smoke. Every step chained with set -e, so any failure fails the run.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 16, failed 0, skipped 0 (packages); exit code 0; duration 15.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `b9edb7333f78` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/Activity.tsx`: test project as it was given to the test
- `projects/input/Models.tsx`: test project as it was given to the test
- `projects/input/node_local.rs`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_071131Z_desktop_b9edb73`
