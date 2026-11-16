# 2026-11-16_075154Z_desktop_29da40f — Open shows an existing setup's choices (dk12)

- **Date (UTC) / duration:** 2026-11-16T07:51:54Z / not recorded
- **Requested by / task or thread:** restructure thread: open an existing setup
- **Commit / branch / PR:** 29da40f4 / claude/project-thread-ewve7w
- **Area / components under test:** desktop (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Open a folder that already has a setup (the dk11 gateway test setup: COMPOSE_PROFILES=gateway, P2P_NODE_SCALE=0, P2P_PUBLIC_HOST=127.0.0.1) and check the form switches to its role and shows its values, and that the command built from them is right. No Docker was used.

## How it was run

dk12-build.cmd from a git archive of 29da40f4 (npm ci, check, view tests, clippy -D warnings, shell tests, core tests, plain release refused, npm run release). Window started in the default role (Node and gateway); folder D:\p2p-ai-ci\dk11\deploy\volunteer pasted, Open, then Show command.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Build: every step exit 0; shell tests 4 of 4; core 26 of 26 (current_setup.rs 2 new); plain release 101 (intended). Open: the role switch moved to Gateway; Gateway id volunteer-gw, Public host name 127.0.0.1; message 'This folder already has a setup; the form shows its current choices...'. Show command: 'setup.sh --role gateway --public-host 127.0.0.1'.

passed 3, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Build 29da40f4 with dk12-build.cmd; open any folder set up with --role gateway --public-host 127.0.0.1.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dk12-1-gateway-role-and-host-filled.jpg`: other evidence
- `artifacts/dk12-2-existing-setup-message.jpg`: other evidence
- `artifacts/dk12-3-show-command.jpg`: other evidence
- `artifacts/dk12-build.cmd`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk12.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_075154Z_desktop_29da40f`
