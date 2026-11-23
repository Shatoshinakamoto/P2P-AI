# 2026-11-23_033910Z_tandemforge-smoke_1b72ce1 — TandemForge desktop build and 16-page browser smoke with the Serve the P2P-AI master toggle

- **Date (UTC) / duration:** 2026-11-23T03:39:10Z / not recorded
- **Requested by / task or thread:** Master gateway plan, phase 5 follow-up
- **Commit / branch / PR:** 1b72ce1 / TandemForge claude/project-thread-o1gemy
- **Area / components under test:** tandemforge-smoke (e2e test)
- **Machine:** cloud container

## What was tested and why

Desktop UI typecheck, i18n check and build, then every page opened in Chromium against the backend, after adding the serve_master toggle to the P2P-AI node page. Also a manual API round trip: PUT /api/p2pai/node/settings with serve_master false came back false in the status.

## How it was run

npm ci; npm run build; backend python server.py on 127.0.0.1:8799 with TANDEMFORGE_FRONTEND_DIST=dist, an empty HOME and an empty TANDEMFORGE_P2PAI_NODE_DIR; node scripts/smoke.mjs. Without TANDEMFORGE_P2PAI_NODE_DIR the /p2p-ai page logs a 400 from /api/p2pai/node/execution; the same happens on main, so it is the test setup, not this change.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 16, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

Build exit 0, smoke: all 16 pages loaded with no errors.

## How to reproduce

Check out commit `1b72ce1` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/build.log`: log of the run
- `logs/smoke.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_033910Z_tandemforge-smoke_1b72ce1`
