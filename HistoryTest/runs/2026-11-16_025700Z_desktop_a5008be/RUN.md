# 2026-11-16_025700Z_desktop_a5008be — Desktop app: hidden sections stay hidden (dk8)

- **Date (UTC) / duration:** 2026-11-16T02:57:00Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** a5008bea / claude/project-thread-ewve7w
- **Area / components under test:** desktop (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Rebuild after the [hidden] CSS fix and check which sections each role shows.

## How it was run

dk8-build.cmd (same steps as dk7), then screen control: Node and gateway, Node, Gateway views without a setup folder.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Build: npm ci, check, view tests, clippy -D warnings, shell tests exit 0; plain cargo build --release refused (101, intended); npm run release exit 0. Node: Join file import shown, no join file box. Gateway and Node and gateway: join file box shown, no Join file import.

passed 7, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Run dk8-build.cmd with dk8-src-a5008bea.tar.gz (git archive of a5008bea) in D:\p2p-ai-ci, then start the exe.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dk8-build.cmd`: other evidence
- `artifacts/dk8-gateway-view.jpg`: other evidence
- `artifacts/dk8-node-view.jpg`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk8.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_025700Z_desktop_a5008be`
