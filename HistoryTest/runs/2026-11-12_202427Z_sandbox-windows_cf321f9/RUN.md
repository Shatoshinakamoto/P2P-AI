# 2026-11-12_202427Z_sandbox-windows_cf321f9 — Windows sandbox runner after the job-environment fix, medium integrity

- **Date (UTC) / duration:** 2026-11-12T20:24:27Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** cf321f9 / not recorded
- **Area / components under test:** sandbox-windows (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-run of the gateway OS tool scripts after the confine helper fix (the helper now passes its own environment), plus TestJobEnvironmentIsTheRunners, the whole sandbox package and cmd/p2psandbox, at true Medium integrity (S-1-16-8192).

## How it was run

Fresh bundle clone of cf321f98 (autocrlf=true), Go 1.27.3, via explorer.exe, KILLALL unset, setup-runner.ps1 not run.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd40-cf321f9` on 2026-11-12T20:24:27Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

TestGatewayOSToolScripts PASS: os_info, disk_usage, processes, toolchains, packages_list, packages_list_filtered (0 bytes as required). TestJobEnvironmentIsTheRunners PASS confined=true and confined=false. TestGatewayProbeOSCommand PASS. Whole sandbox package ok (24 PASS, KillAll SKIP). cmd/p2psandbox 7/7 PASS.

passed 33, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

All pass; no other test broke under the minimal environment.

## How to reproduce

Clone cf321f98 on Windows; at medium integrity run the go test commands in P2P-AI-Nodes/Go.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd40-cf321f9/about.txt`: log of the run
- `logs/rd40-cf321f9/rd40-clone.log`: log of the run
- `logs/rd40-cf321f9/rd40-cmd.log`: log of the run
- `logs/rd40-cf321f9/rd40-env.log`: log of the run
- `logs/rd40-cf321f9/rd40-nonelev-whoami.integrity.txt`: log of the run
- `logs/rd40-cf321f9/rd40-osscripts.log`: log of the run
- `logs/rd40-cf321f9/rd40-sandbox.log`: log of the run
- `logs/rd40-cf321f9/rd40-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_202427Z_sandbox-windows_cf321f9`
