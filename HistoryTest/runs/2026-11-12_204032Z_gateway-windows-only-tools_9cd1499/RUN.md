# 2026-11-12_204032Z_gateway-windows-only-tools_9cd1499 — os-windows toolkit: services_status and event_log_tail, re-run with the corrected harness

- **Date (UTC) / duration:** 2026-11-12T20:40:32Z / 234.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 9cd14998aba3cbd16004b92a280acba866c1ea43 / claude/project-thread-zbymsc
- **Area / components under test:** gateway-windows-only-tools (unit test)
- **Machine:** cloud container

## What was tested and why

Re-run of 2026-11-12_203501Z_gateway-windows-only-tools_b92036c (same code, commit b92036c plus docs) after correcting the harness: the event log script's own check compares the log name without case (as Windows does), and mutation output is read with grep -a. Checks gofmt, vet for three systems, every gateway test with -race, the new tests by name, govulncheck, eleven mutations each caught by a named test, the seven Windows scripts identical in the gateway and the node's Windows test, PowerShell 7 parse of all seven and the event log script's refusal of bad settings, and the node module's Windows test build.

## How it was run

bash winonly_checks.sh: go 1.27.4 in the cloud container; mutations in a mktemp copy of the module; PowerShell 7.4 in the pinned mcr.microsoft.com/powershell container by digest, no network, no capabilities, read-only root.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 24, failed 0, skipped 0 (tests); exit code 0; duration 234.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9cd14998aba3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_204032Z_gateway-windows-only-tools_9cd1499`
