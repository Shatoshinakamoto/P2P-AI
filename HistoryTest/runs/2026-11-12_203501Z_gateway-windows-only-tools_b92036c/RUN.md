# 2026-11-12_203501Z_gateway-windows-only-tools_b92036c — os-windows toolkit: services_status and event_log_tail (Windows VM release)

- **Date (UTC) / duration:** 2026-11-12T20:35:01Z / 281.3 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** b92036c93d51b7bdd9b839d52482f9f9548cd2cc (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** gateway-windows-only-tools (unit test)
- **Machine:** cloud container

## What was tested and why

Two Windows-only read tools of the Go gateway, each a fixed Windows PowerShell script sent only to a project copy on a Windows runner; their arguments (a filter; a log name and a count) pass allow-lists and travel in the job environment. On a Linux copy they must be refused at every call, hidden, refused by agent runs and skipped by bundles. Checks gofmt, vet for three systems, every gateway test with -race, the new tests by name, govulncheck, eleven mutations (each rule removed must make a named test fail, including one 3c and one 3d rule), that the seven Windows scripts are byte-identical in the gateway and the node's Windows test, that PowerShell 7 parses all seven and that the event log script refuses bad settings itself, and that the node module's Windows test builds.

## How it was run

bash winonly_checks.sh: go 1.27.4 in the cloud container; mutations in a mktemp copy of the module; PowerShell 7.4 in the pinned mcr.microsoft.com/powershell container by digest, no network, no capabilities, read-only root. Windows PowerShell 5.1 runs the scripts on the PC (sys_windows_test.go TestGatewayOSToolScripts).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 24, failed 0, skipped 0 (tests); exit code 1; duration 281.3 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `b92036c93d51` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/pwsh_checks.ps1`: test project as it was given to the test
- `projects/input/scripts_same.py`: test project as it was given to the test
- `projects/input/winonly_checks.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_203501Z_gateway-windows-only-tools_b92036c`
