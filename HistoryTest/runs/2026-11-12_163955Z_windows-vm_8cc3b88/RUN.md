# 2026-11-12_163955Z_windows-vm_8cc3b88 — setup.sh --windows stops without KVM

- **Date (UTC) / duration:** 2026-11-12T16:39:55Z / 0.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 8cc3b88b6aba66732ccdb292f243b53466b7e518 / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm (integration test)
- **Machine:** cloud container

## What was tested and why

Pheonix's rule for the with-Windows release: setup checks for KVM and stops with a clear message when it is missing. This cloud container has no KVM, so the check must stop setup with exit 2 before any file is written; a /dev/kvm node that cannot be opened must give the 'cannot write it' message; out-of-range --windows-* values must be refused.

## How it was run

kvm_stop.sh (in projects/input): setup.sh --windows --no-build --mock-ollama --no-start twice (no device; a fake device node made with mknod c 10 232, TEST ONLY, removed afterwards), comparing the folder listing before and after; then five bad option values. The VM-ready path (KVM present) cannot run here and is left to the PC run.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 1, skipped 0 (packages); exit code 1; duration 0.7 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `8cc3b88b6aba` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/kvm_stop.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_163955Z_windows-vm_8cc3b88`
