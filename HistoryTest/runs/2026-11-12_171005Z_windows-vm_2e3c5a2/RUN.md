# 2026-11-12_171005Z_windows-vm_2e3c5a2 — Windows VM hardening: docs bundle, API docs, checker tests, shell bounds

- **Date (UTC) / duration:** 2026-11-12T17:10:05Z / 1.3 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 2e3c5a2f4b72b62a3244c9406615dc76bc1cd619 / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm (unit test)
- **Machine:** cloud container

## What was tested and why

After the VNC fix, the deny-by-default environment and the KVM check order, merged with main: DOCUMENTATION.md up to date, every API route documented, the docs checkers' and the compose hardening check's tests, setup.sh's regex bounds and token tests, bash -n of setup.sh and the entry wrapper.

## How it was run

Scratch harness docs_checks.sh (copied into projects/input), Python 3 standard library.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 42, failed 0, skipped 0 (tests); exit code 0; duration 1.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2e3c5a2f4b72` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/docs_checks.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_171005Z_windows-vm_2e3c5a2`
