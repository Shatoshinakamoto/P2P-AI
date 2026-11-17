# 2026-11-17_002559Z_desktop_6c76892 — Desktop app R2: Edit limits on API keys (cloud)

- **Date (UTC) / duration:** 2026-11-17T00:25:59Z / not recorded
- **Requested by / task or thread:** desktop redesign R2 thread
- **Commit / branch / PR:** 6c76892a / 512
- **Area / components under test:** desktop (e2e test)
- **Machine:** cloud container

## What was tested and why

Edit limits on the API keys page (monthly cap and lowest node trust), through the new update_key command and core keys::update (PATCH).

## How it was run

core: fmt, clippy -D warnings, cargo test (new update_body allow-list test). app: check, npm test, npm audit, build, ui-smoke (new check: Edit limits, Cancel on the public question changes nothing, Allow public sends id, cap 2000 and trust public; no Edit on the admin key).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

core 36 tests pass; view 15 tests pass; audit 0; UI smoke 30 of 30 in light and dark, no CSP violations or remote requests. The Tauri shell compiles on the PC later.

passed 81, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

every step exited 0

## How to reproduce

cd P2P-AI-Desktop/core && cargo test; cd ../app && npm ci && npm test && npm run build && npm run ui-smoke

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/ui-smoke-shots/audit-dark.png`: other evidence
- `artifacts/ui-smoke-shots/containers-light.png`: other evidence
- `artifacts/ui-smoke-shots/home-light.png`: other evidence
- `artifacts/ui-smoke-shots/keys-dark.png`: other evidence
- `artifacts/ui-smoke-shots/nodes-dark.png`: other evidence
- `artifacts/ui-smoke-shots/nodes-light.png`: other evidence
- `artifacts/ui-smoke-shots/overview-dark.png`: other evidence
- `artifacts/ui-smoke-shots/overview-light.png`: other evidence
- `artifacts/ui-smoke-shots/setup-light.png`: other evidence
- `artifacts/ui-smoke-shots/tools-light.png`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/core.txt`: log of the run
- `logs/view.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_002559Z_desktop_6c76892`
