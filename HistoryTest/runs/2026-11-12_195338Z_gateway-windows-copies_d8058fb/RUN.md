# 2026-11-12_195338Z_gateway-windows-copies_d8058fb — Gateway: Windows project copies and Desktop Commander in Windows (part 3c), on main

- **Date (UTC) / duration:** 2026-11-12T19:53:38Z / 278.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** d8058fbf184d72fd78992e6f3a29108db64fb8b3 / claude/project-thread-zbymsc
- **Area / components under test:** gateway-windows-copies (unit test)
- **Machine:** cloud container

## What was tested and why

Part 3c on main after PR #451 (d8058fbf): copies with os windows only on a confirmed Windows runner (allow-listed, bounded body; kept after a delta); copies without it never there; on a Windows copy only run_command and the process tools run, the others are refused per call, hidden from the list, refused by agent runs and skipped by bundles. The 3b rules are re-checked with it.

## How it was run

routing_checks.sh: gofmt, go vet for linux, windows and darwin, go test -race of the whole gateway module, the new tests verbose, govulncheck, fifteen mutations in a mktemp copy of the module (a mutation counts only when a named test fails), an argv-equality check between probe.go and sys_windows_test.go, and node module vet and test -c for GOOS=windows. Go 1.27.4.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 9, failed 0, skipped 0 (tests); exit code 0; duration 278.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d8058fbf184d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/argv_same.py`: test project as it was given to the test
- `projects/input/routing_checks.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_195338Z_gateway-windows-copies_d8058fb`
