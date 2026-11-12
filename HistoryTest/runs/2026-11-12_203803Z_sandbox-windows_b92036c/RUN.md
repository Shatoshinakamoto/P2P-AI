# 2026-11-12_203803Z_sandbox-windows_b92036c — Gateway os-windows toolkit scripts incl. services and event log, medium integrity

- **Date (UTC) / duration:** 2026-11-12T20:38:03Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** b92036c / not recorded
- **Area / components under test:** sandbox-windows (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

TestGatewayOSToolScripts with the four new subtests (services_status, services_status_filtered, event_log_tail_system, event_log_tail_application), TestJobEnvironmentIsTheRunners and the whole sandbox package at true Medium integrity (S-1-16-8192).

## How it was run

Fresh bundle clone of b92036c9 (autocrlf=true), Go 1.27.3, via explorer.exe, KILLALL unset, setup-runner.ps1 not run.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd41-b92036c` on 2026-11-12T20:38:03Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All 10 OS tool subtests PASS: os_info 227 bytes, disk_usage 116, processes 860, toolchains 443, packages_list 14743, packages_list_filtered 0, services_status 17281, services_status_filtered 0, event_log_tail_system 931, event_log_tail_application 418 (stderr 0 each, no error line). TestJobEnvironmentIsTheRunners PASS both modes. Whole sandbox package ok, KillAll SKIP.

passed 14, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

All pass; the event logs are readable at low integrity.

## How to reproduce

Clone b92036c9 on Windows; at medium integrity run the go test commands in P2P-AI-Nodes/Go.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd41-b92036c/about.txt`: log of the run
- `logs/rd41-b92036c/rd41-clone.log`: log of the run
- `logs/rd41-b92036c/rd41-env.log`: log of the run
- `logs/rd41-b92036c/rd41-nonelev-whoami.integrity.txt`: log of the run
- `logs/rd41-b92036c/rd41-osscripts.log`: log of the run
- `logs/rd41-b92036c/rd41-sandbox.log`: log of the run
- `logs/rd41-b92036c/rd41-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_203803Z_sandbox-windows_b92036c`
