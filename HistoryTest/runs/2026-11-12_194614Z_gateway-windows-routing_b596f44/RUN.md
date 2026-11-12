# 2026-11-12_194614Z_gateway-windows-routing_b596f44 — Gateway: Windows probe, OS routing and Windows project copies (parts 3b and 3c)

- **Date (UTC) / duration:** 2026-11-12T19:46:14Z / 305.0 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** b596f44fd6d3b39b8342ea3422a110cce1bfee1b / PR #451
- **Area / components under test:** gateway-windows-routing (unit test)
- **Machine:** cloud container

## What was tested and why

The Go gateway's Windows rules on PR #451 with part 3c added (b596f44f): the PowerShell probe step and its allow-list; runs without an OS and copies without os windows never on a Windows runner; copies with os windows only on a confirmed Windows runner (allow-listed, bounded body; kept after a delta); on a Windows copy only run_command and the process tools run, the others are refused per call, hidden from the list, refused by agent runs and skipped by bundles. Also the node module's Windows build of the matching runner test.

## How it was run

routing_checks.sh: gofmt, go vet for linux, windows and darwin, go test -race of the whole gateway module, the new tests verbose, govulncheck, fifteen mutations in a mktemp copy of the module (each must make its test fail), an argv-equality check between probe.go and sys_windows_test.go, and node module vet and test -c for GOOS=windows. Go 1.27.4.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 9, failed 0, skipped 0 (tests); exit code 0; duration 305.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `b596f44fd6d3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/argv_same.py`: test project as it was given to the test
- `projects/input/routing_checks.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_194614Z_gateway-windows-routing_b596f44`
