# 2026-11-12_201603Z_sandbox-windows_dbb5fd4 — Gateway Windows OS tool scripts in a confined job, medium integrity

- **Date (UTC) / duration:** 2026-11-12T20:16:03Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** dbb5fd4 / not recorded
- **Area / components under test:** sandbox-windows (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Windows VM part 3d: the gateway's PowerShell OS tool scripts (os_info, disk_usage, processes, toolchains, packages_list, packages_list with a filter) in a real confined job, at true Medium integrity (S-1-16-8192).

## How it was run

Fresh bundle clone of dbb5fd4a (autocrlf=true), Go 1.27.3, started via explorer.exe, P2P_SANDBOX_TEST_KILLALL unset, setup-runner.ps1 not run. go test -count=1 -v ./internal/sandbox/ -run 'TestGatewayOSToolScripts|TestGatewayProbeOSCommand', then the whole package.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd39-dbb5fd4` on 2026-11-12T20:16:03Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

TestGatewayProbeOSCommand PASS. TestGatewayOSToolScripts FAIL: the five scripts ran (os_info 227 bytes, disk_usage 116, processes 859, toolchains 700, packages_list 14743, stderr 0 each); the filtered packages_list printed the full package list instead of nothing. Whole package: only TestGatewayOSToolScripts fails.

passed 1, failed 1, skipped not counted.

## Failures and analysis

packages_list with a filter that matches nothing must print no output, but it printed the unfiltered list (the filter in the environment is not applied in the confined job).

## Verdict: fail

One subtest fails: the package filter.

## How to reproduce

Clone dbb5fd4a on Windows; at medium integrity run the go test command above in P2P-AI-Nodes/Go.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd39-dbb5fd4/about.txt`: log of the run
- `logs/rd39-dbb5fd4/rd39-clone.log`: log of the run
- `logs/rd39-dbb5fd4/rd39-env.log`: log of the run
- `logs/rd39-dbb5fd4/rd39-nonelev-whoami.integrity.txt`: log of the run
- `logs/rd39-dbb5fd4/rd39-osscripts.log`: log of the run
- `logs/rd39-dbb5fd4/rd39-sandbox.log`: log of the run
- `logs/rd39-dbb5fd4/rd39-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_201603Z_sandbox-windows_dbb5fd4`
