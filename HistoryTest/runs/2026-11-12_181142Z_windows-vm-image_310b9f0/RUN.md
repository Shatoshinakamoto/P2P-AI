# 2026-11-12_181142Z_windows-vm-image_310b9f0 — Windows VM image: runner program is present and reproducible

- **Date (UTC) / duration:** 2026-11-12T18:11:42Z / 0.6 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 310b9f0c42ece0ec0a1f837506f8de7992bad7db (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm-image (integration test)
- **Machine:** cloud container

## What was tested and why

The rebuilt p2p-ai/windows-vm:dev image (deploy/Dockerfile.windows-vm with the runner build stage): /oem holds install.bat and p2p/{p2psandbox.exe,setup-runner.ps1,config.ps1}; the scripts equal the repository's; p2psandbox.exe is a PE file whose SHA-256 equals a local build of the same source with Go 1.27.4 and the Dockerfile's flags (-buildvcs=false -trimpath -ldflags=-s -w -buildid=).

## How it was run

bash image_exe_check.sh from the repository root: docker create + docker cp of /oem (nothing is started), diff -r against deploy/volunteer/windows/oem, then a local GOTOOLCHAIN=go1.27.4 GOOS=windows GOARCH=amd64 CGO_ENABLED=0 build and sha256sum of both files.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_181142Z_windows-vm-image_310b9f0`
