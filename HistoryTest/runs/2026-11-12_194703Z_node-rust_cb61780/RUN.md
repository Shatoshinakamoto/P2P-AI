# 2026-11-12_194703Z_node-rust_cb61780 — Rust node tests on Windows (gnu toolchain)

- **Date (UTC) / duration:** 2026-11-12T19:47:03Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** cb61780 / not recorded
- **Area / components under test:** node-rust (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Rust node tests on Windows (gnu toolchain)

## How it was run

Fresh bundle clone (autocrlf=true) on the Windows PC, Go 1.27.3, Python 3.12.0, Node 24.21, cargo 1.99.1; no Docker containers started. Command: cargo test in P2P-AI-Nodes/Rust

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd38-cb61780` on 2026-11-12T19:47:03Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All test binaries ok (e.g. 62 passed, 31 passed, 26 passed), 0 failed.

passed 1, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

cargo test ok.

## How to reproduce

Clone cb61780 on Windows and run: cargo test in P2P-AI-Nodes/Rust

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd38-cb61780/about.txt`: log of the run
- `logs/rd38-cb61780/rd38-cargo.log`: log of the run
- `logs/rd38-cb61780/rd38-clone.log`: log of the run
- `logs/rd38-cb61780/rd38-env.log`: log of the run
- `logs/rd38-cb61780/rd38-nonelev-whoami.integrity.txt`: log of the run
- `logs/rd38-cb61780/rd38-pin-done.txt`: log of the run
- `logs/rd38-cb61780/rd38-pin.cmd`: log of the run
- `logs/rd38-cb61780/rd38-pip.log`: log of the run
- `logs/rd38-cb61780/rd38-probe-nonelev.log`: log of the run
- `logs/rd38-cb61780/rd38-python.log`: log of the run
- `logs/rd38-cb61780/rd38-sandbox-nonelev.log`: log of the run
- `logs/rd38-cb61780/rd38-setup-pin-docker.log`: log of the run
- `logs/rd38-cb61780/rd38-setup-pin.log`: log of the run
- `logs/rd38-cb61780/rd38-setup-pin2.log`: log of the run
- `logs/rd38-cb61780/rd38-sha.txt`: log of the run
- `logs/rd38-cb61780/rd38-ts-npmci.log`: log of the run
- `logs/rd38-cb61780/rd38-ts.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_194703Z_node-rust_cb61780`
