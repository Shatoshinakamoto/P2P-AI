# 2026-11-12_201228Z_gateway-windows-os-tools_dbb5fd4 — Windows builds of the OS inspection tools (Windows VM release, part 3d), on the commit

- **Date (UTC) / duration:** 2026-11-12T20:12:28Z / 190.0 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** dbb5fd4a9ffb5a0d47617c743007b56a20a1673e / claude/project-thread-zbymsc
- **Area / components under test:** gateway-windows-os-tools (unit test)
- **Machine:** cloud container

## What was tested and why

Re-run of 2026-11-12_200749Z_gateway-windows-os-tools_9485b2e on the committed change, with the scorecard's copy of os_info regenerated. The gateway's os_info, disk_usage, processes, toolchains and packages_list tools get a fixed Windows PowerShell build each, sent when a project copy is on a Windows runner; packages_list's filter travels as data in the job environment. Checks gofmt, vet for three systems, every gateway test with -race, the new tests by name, govulncheck, seven mutations (each rule removed must make a named test fail), that the scripts are byte-identical in the gateway and the node's Windows test, that PowerShell 7 parses all five scripts and runs the three that work on Linux, and that the node module's Windows test builds.

## How it was run

bash winos_checks.sh: go 1.27.4 in the cloud container; mutations run in a mktemp copy of the module; PowerShell 7.4 runs in the pinned mcr.microsoft.com/powershell container by digest with no network, no capabilities and a read-only root. Windows PowerShell 5.1 itself runs on the PC (sys_windows_test.go TestGatewayOSToolScripts).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 20, failed 0, skipped 0 (tests); exit code 0; duration 190.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `dbb5fd4a9ffb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/argv_same.py`: test project as it was given to the test
- `projects/input/pwsh_checks.ps1`: test project as it was given to the test
- `projects/input/scripts_same.py`: test project as it was given to the test
- `projects/input/winos_checks.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_201228Z_gateway-windows-os-tools_dbb5fd4`
