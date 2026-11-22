# 2026-11-22_205112Z_release-app_680f313 — Real Linux installer build on the PC with the PR 603 Docker volumes (cargo off the Windows drive)

- **Date (UTC) / duration:** 2026-11-22T20:51:12Z / 129.0 s
- **Requested by / task or thread:** thread: Docker/Podman instead of WSL (WSL cargo fix check, PR 603)
- **Commit / branch / PR:** 680f3134 / 621
- **Area / components under test:** release-app (build test)
- **Machine:** user PC (Windows)

## What was tested and why

PR 603 moved the Linux installer build's tree, target/ and crate cache from Windows bind mounts into Docker volumes, so cargo no longer works across the WSL/Windows file boundary. This is its first real build on the Windows PC.

## How it was run

Fresh depth-1 clone of main 680f3134 on D:, Docker Desktop 29.9.2 (WSL 2). release_app.py build --platform linux --allow-dirty, run hidden. Try 2 after regenerating THIRD-PARTY-NOTICES.txt in the throwaway clone.

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Try 1: stopped at the licence gate in 31 s (main's THIRD-PARTY-NOTICES.txt stale: url 2.5.9, form_urlencoded 1.2.3). Try 2: pass in 2 min 9 s; cargo release build 1 min 27 s inside the container's volume; .deb and .rpm 6.01 MiB each, SBOM written, rc=0. Only the named crate-cache volume p2p-ai-tauri-cargo remains; the per-build volume was removed.

passed 1, failed 0, skipped not counted; duration 129.0 s.

## Failures and analysis

Try 1 failure is main's stale notices file, now regenerated on PR 621's branch (--check passes). Whether Windows showed the WSL performance tip cannot be seen remotely.

## Verdict: pass

No reason recorded.

## How to reproduce

D:\p2p-ai-ci\wsl1\run.cmd then run2.cmd (batch files in artifacts are not committed; steps in RUN.md)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/pc-linux-build.md`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-22_205112Z_release-app_680f313`
