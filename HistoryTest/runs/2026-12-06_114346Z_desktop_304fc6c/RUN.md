# 2026-12-06_114346Z_desktop_304fc6c — PC click-through: hardware gating and Show anyway (PR 661)

- **Date (UTC) / duration:** 2026-12-06T11:43:46Z / 0.0 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 304fc6cf / PR 661
- **Area / components under test:** desktop (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

The release build of the desktop app on Pheonix's Windows PC: real facts line, greyed choice values, a faked small-PC reply (2 GB, no virtualization) greying the whole form and disabling Set up, Show anyway (confirm once) re-enabling with warnings, turning it off, and real facts again.

## How it was run

hw1-build.cmd (clone branch, npm ci, npm test 40/40, core cargo test hardware 9/9, npm run release), then node hw-drive.mjs over the WebView2 debugging port on 127.0.0.1 with APPDATA set to a test folder; Set up and Start never pressed.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

6 of 6 checks pass. Facts: Windows, 24 threads, 96 GB memory, 673 GB free on D:, virtualization on, GPUs AMD 8 GB and AMD 20 GB. Greyed on this PC: unified-128 profile, NVIDIA, AMD (Linux only), CUDA, Metal. Two bugs found by earlier attempts were fixed before this run (attempts.txt).

passed 6, failed 0, skipped not counted; exit code 0; duration 0.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

On the PC: D:\p2p-ai-ci\hw1-build.cmd, then cd D:\p2p-ai-ci\tools\cdp && node hw-drive.mjs D:\p2p-ai-ci\hw1-target\release\p2p-desktop.exe D:\p2p-ai-ci\hw1-appdata <out>

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/attempts.txt`: other evidence
- `artifacts/screenshots-sha256.txt`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/log.txt`: log of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_114346Z_desktop_304fc6c`
