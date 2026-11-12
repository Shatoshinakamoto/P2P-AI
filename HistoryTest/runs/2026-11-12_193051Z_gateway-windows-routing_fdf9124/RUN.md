# 2026-11-12_193051Z_gateway-windows-routing_fdf9124 — Gateway: Windows probe step and OS routing (part 3b), merged with main

- **Date (UTC) / duration:** 2026-11-12T19:30:51Z / 237.8 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** fdf91241e0211677722f95004aee8690cc8d23d3 / claude/project-thread-zbymsc
- **Area / components under test:** gateway-windows-routing (unit test)
- **Machine:** cloud container

## What was tested and why

The Go gateway's Windows rules on the tree merged with main (fdf91241): PowerShell OS step for runners that claim Windows, read with an allow-list; runs that name no OS and project copies never go to a Windows runner (also a ready copy on a node whose runner reports Windows later is not reused); runs that ask for os windows go only to a Windows runner whose probe confirmed it. Also the node module's Windows build of the matching runner test.

## How it was run

routing_checks.sh: gofmt, go vet for linux, windows and darwin, go test -race of the whole gateway module, the six new tests verbose, govulncheck, seven mutations in a mktemp copy of the module (each must make its test fail), an argv-equality check between probe.go and sys_windows_test.go, and node module vet and test -c for GOOS=windows. Go 1.27.4.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 0 (tests); exit code 0; duration 237.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `fdf91241e021` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/argv_same.py`: test project as it was given to the test
- `projects/input/routing_checks.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_193051Z_gateway-windows-routing_fdf9124`
