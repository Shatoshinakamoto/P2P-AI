# 2026-11-12_170900Z_windows-vm_36cafcc — setup.sh --windows stops without KVM, before the Windows VM image is needed

- **Date (UTC) / duration:** 2026-11-12T17:09:00Z / 1.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 36cafcc10db6d9c2d3f748156784e4b90c7aecad (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm (integration test)
- **Machine:** cloud container

## What was tested and why

After moving the KVM check into the small probe image: with no /dev/kvm setup stops with exit 2 and the KVM message before writing any file, also when the Windows VM image is not there yet (PC run rd29 found the 1 GB image was built first); a /dev/kvm node that cannot be opened gives the 'cannot write it' message; out-of-range --windows-* values are refused.

## How it was run

Scratch harness kvm_stop.sh (copied into projects/input): setup.sh --windows --no-build --mock-ollama --no-start with p2p-ai/ollama-guard:dev and p2p-ai/windows-vm:dev built from this commit; the Windows image hidden for one case by retagging; a TEST ONLY fake device node (mknod c 10 232) for the unwritable case.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 1.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `36cafcc10db6` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/kvm_stop.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_170900Z_windows-vm_36cafcc`
