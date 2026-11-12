# 2026-11-12_192601Z_gateway-windows-routing_cfa31a1 — Gateway: Windows probe step and OS routing (part 3b), re-run

- **Date (UTC) / duration:** 2026-11-12T19:26:01Z / 188.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** cfa31a13ba9bed192036d366b08add02e9eeb24c (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** gateway-windows-routing (unit test)
- **Machine:** cloud container

## What was tested and why

Re-run of 2026-11-12_192120Z_gateway-windows-routing_cfa31a1 on the same tree after fixing the harness's verbose-test step (bash with pipefail instead of PIPESTATUS in dash). Same checks: the Go gateway's Windows probe step and OS routing, and the node module's Windows build of the matching runner test.

## How it was run

routing_checks.sh: gofmt, go vet for linux, windows and darwin, go test -race of the whole gateway module, the new tests verbose, govulncheck, six mutations in a mktemp copy of the module (each must make its test fail), an argv-equality check between probe.go and sys_windows_test.go, and node module vet and test -c for GOOS=windows. Go 1.27.4.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 0 (tests); exit code 0; duration 188.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `cfa31a13ba9b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/argv_same.py`: test project as it was given to the test
- `projects/input/routing_checks.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_192601Z_gateway-windows-routing_cfa31a1`
