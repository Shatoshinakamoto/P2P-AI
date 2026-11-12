# 2026-11-12_182141Z_windows-vm-image_310b9f0 — Windows VM image: runner program and final scripts

- **Date (UTC) / duration:** 2026-11-12T18:21:41Z / 0.6 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 310b9f0c42ece0ec0a1f837506f8de7992bad7db (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm-image (integration test)
- **Machine:** cloud container

## What was tested and why

The same check as run 2026-11-12_181142Z_windows-vm-image_310b9f0 on the image rebuilt after the last script changes (config.ps1 and setup-runner.ps1 review fixes, the wrapper's key-link refusal): /oem holds install.bat and p2p/{p2psandbox.exe,setup-runner.ps1,config.ps1} equal to the repository's, and p2psandbox.exe has the SHA-256 of a local Go 1.27.4 build with the Dockerfile's flags.

## How it was run

bash image_exe_check.sh from the repository root (docker create + docker cp of /oem, diff -r, local build, sha256sum).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `310b9f0c42ec` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/image_exe_check.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_182141Z_windows-vm-image_310b9f0`
