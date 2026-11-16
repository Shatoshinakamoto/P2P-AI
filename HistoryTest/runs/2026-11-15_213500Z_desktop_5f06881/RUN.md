# 2026-11-15_213500Z_desktop_5f06881 — Desktop app after the first-look fixes (dk6)

- **Date (UTC) / duration:** 2026-11-15T21:35:00Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 5f068814 / #497
- **Area / components under test:** desktop (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Rebuild and use the window again after moving the node view's gateway id to the join group and naming an empty Status.

## How it was run

D:\p2p-ai-ci\dk6-build.cmd (same steps as dk5), then screen control on the window: open the setup folder, Node view, Show command, Status. Set up, Start and Stop were not pressed.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

npm ci, check, 7 of 7 view tests, clippy -D warnings, 2 of 2 shell tests: pass. Plain cargo build --release refused (exit 101, intended); npm run release exit 0. Node view: Gateway id now under 'Join someone else's gateway', no 'Your own gateway' group; preview 'setup.sh --role node'; Status 'Nothing of this setup is running yet. (exit code 0)'.

passed 7, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Run dk6-build.cmd with dk6-src-5f068814.tar.gz (git archive of 5f068814) in D:\p2p-ai-ci.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dk6-build.cmd`: other evidence
- `artifacts/dk6-node-view.jpg`: other evidence
- `artifacts/dk6-show-command-node.jpg`: other evidence
- `artifacts/dk6-status-empty.jpg`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk6.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_213500Z_desktop_5f06881`
