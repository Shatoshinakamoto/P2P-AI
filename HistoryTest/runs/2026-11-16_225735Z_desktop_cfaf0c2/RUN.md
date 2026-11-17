# 2026-11-16_225735Z_desktop_cfaf0c2 — Desktop app R2: core and view checks (cloud)

- **Date (UTC) / duration:** 2026-11-16T22:57:35Z / not recorded
- **Requested by / task or thread:** desktop redesign R2 thread
- **Commit / branch / PR:** cfaf0c21 / 512
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

The R2 code: the new read-only core module observe.rs (container list parser, service-name allow-list, gateway overview, jobs and audit parsers) and the view's pure logic (pages per role, container tone, durations, log filter).

## How it was run

core: cargo fmt --check, cargo clippy --all-targets -D warnings, cargo test. app: npm run check (tsc), npm test (model.test.ts and the new view.test.ts), npm run build, npm audit. The Tauri shell is not compiled here (no webkit2gtk); the PC run covers it.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

core: fmt ok, clippy ok, 33 tests pass (5 new in observe: allow-list refuses -v, --follow, upper case, spaces, ../; ps parser reads NDJSON and arrays and drops bad names; overview cuts names to 80 chars and fails closed on non-JSON; job progress clamped; audit path keeps text with newlines removed). view: tsc ok, 15 tests pass (5 new), build ok, npm audit 0 vulnerabilities.

passed 48, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

every step exited 0

## How to reproduce

cd P2P-AI-Desktop/core && cargo test; cd ../app && npm ci && npm run check && npm test && npm run build && npm audit

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/core.txt`: log of the run
- `logs/view.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_225735Z_desktop_cfaf0c2`
