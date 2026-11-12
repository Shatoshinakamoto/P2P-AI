# 2026-11-12_065021Z_sandbox_1e01729 — Sandbox smoke for the typescript, rust and cpp nodes with SMOKE_SANDBOX_NO_INPUTS=1

- **Date (UTC) / duration:** 2026-11-12T06:50:21Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 1e01729ecaa348b1d4e0450450f14a7a6eaf2315 / not recorded
- **Area / components under test:** sandbox (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Run the sandbox smoke against a real dev-core-debian12 runner for each node language that forwards sandbox jobs (PRs #319, #326, #327).

## How it was run

Windows PC, Docker Desktop, compose projects rd8-typescript, rd8-rust and rd8-cpp one after the other, no host ports. These ran at 06:50-06:54Z, while the enterprise-gaps thread rebuilt p2p-ai/gateway:dev (06:37-06:57Z); the gateway used may have been its build (main plus a busy-node fix).

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T07:29:47Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

51/51 checks passed for typescript, for rust and for cpp.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None.

## Verdict: pass

All checks passed; see the note about the shared gateway image.

## How to reproduce

Check out commit `1e01729ecaa3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/sbx/rd8-genenv.log`: log of the run
- `logs/sbx/rd8-sbx-cpp-node.log`: log of the run
- `logs/sbx/rd8-sbx-cpp.log`: log of the run
- `logs/sbx/rd8-sbx-rust-node.log`: log of the run
- `logs/sbx/rd8-sbx-rust.log`: log of the run
- `logs/sbx/rd8-sbx-typescript-node.log`: log of the run
- `logs/sbx/rd8-sbx-typescript.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_065021Z_sandbox_1e01729`
