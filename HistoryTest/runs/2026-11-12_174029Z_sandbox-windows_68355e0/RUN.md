# 2026-11-12_174029Z_sandbox-windows_68355e0 — Windows sandbox runner (slice 2a): cloud build, vet, test compile on the final code

- **Date (UTC) / duration:** 2026-11-12T17:40:29Z / 33.5 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 68355e0f7f1bb12a4e9f4eacb1735d710bf02412 (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** sandbox-windows (unit test)
- **Machine:** cloud container

## What was tested and why

Repeat of run 2026-11-12_173456Z_sandbox-windows_68355e0 on the code as committed: after that run main_windows.go changed (comments, and the unused Linux-only exit-3 hook removed). Builds, vets and compiles the Windows tests for amd64 and arm64, and checks that the Linux sandbox, runner command and node suites still pass and go vet ./... is clean. The Windows tests themselves run on the PC.

## How it was run

bash cloud_checks.sh (GOTOOLCHAIN=go1.27.4), as in the earlier run.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 33.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `68355e0f7f1b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/cloud_checks.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_174029Z_sandbox-windows_68355e0`
