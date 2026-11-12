# 2026-11-12_163904Z_windows-vm_8cc3b88 — Windows VM entry wrapper: refusals and the prepared marker

- **Date (UTC) / duration:** 2026-11-12T16:39:04Z / 35.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 8cc3b88b6aba66732ccdb292f243b53466b7e518 / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm (integration test)
- **Machine:** cloud container

## What was tested and why

The entry wrapper of p2p-ai/windows-vm:dev (built from this commit; the wrapper's SHA-256 in the image matches the file) must refuse every setting that would widen the VM's reach or break its allow-lists, never print the password, refuse a run without a prepared VM, require the Microsoft-only proxy in prepare mode, reach dockur's own entry with good settings, and write /storage/p2p-prepared only after a clean, unprompted exit of dockur's entry.

## How it was run

wrapper_cases.sh (in projects/input): 28 docker run cases with one setting changed each (no network, cap_drop ALL plus SETUID/SETGID, a test password file mounted as the secret, KVM=N), checking exit code and message; then 3 prepare-mode cases with a stub bind-mounted over /run/entry.sh (TEST ONLY): exit 0 -> marker, exit 68 -> exit 4 and no marker, docker stop -> exit 4 and no marker.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 35.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `8cc3b88b6aba` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/wrapper_cases.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_163904Z_windows-vm_8cc3b88`
