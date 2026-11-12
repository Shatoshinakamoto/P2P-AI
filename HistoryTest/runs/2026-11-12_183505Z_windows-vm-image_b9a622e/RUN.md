# 2026-11-12_183505Z_windows-vm-image_b9a622e — Windows VM image: committed state of part 2b

- **Date (UTC) / duration:** 2026-11-12T18:35:05Z / 1.6 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** b9a622e3c5d169429285c4b4bfb1997a0d6bf3e3 (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm-image (integration test)
- **Machine:** cloud container

## What was tested and why

The image check on the image rebuilt from the state committed for the part 2b PR (after comment-only edits to install.bat and setup-runner.ps1): /oem equals the repository's and p2psandbox.exe has the SHA-256 of a local Go 1.27.4 build.

## How it was run

bash image_exe_check.sh from the repository root.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 1.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `b9a622e3c5d1` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/image_exe_check.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_183505Z_windows-vm-image_b9a622e`
