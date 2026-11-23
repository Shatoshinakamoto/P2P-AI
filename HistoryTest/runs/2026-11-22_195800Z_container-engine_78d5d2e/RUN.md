# 2026-11-22_195800Z_container-engine_78d5d2e — Volunteer setup on Podman's Windows WSL machine (Podman 5.8.10, rootless): two fixes found, stops at missing cgroup cont

- **Date (UTC) / duration:** 2026-11-22T19:58:00Z / 330.0 s
- **Requested by / task or thread:** thread: Docker/Podman instead of WSL (E3 PC test)
- **Commit / branch / PR:** 78d5d2e0fc0dcfb222e5c0cefee1fed21241c9d9 / claude/project-thread-0fo2r5
- **Area / components under test:** container-engine (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Owner's choice E3: install Podman Desktop on the PC and run the volunteer setup on a podman machine, the first real Windows run of the Podman support from PR 609.

## How it was run

winget RedHat.Podman-Desktop 1.30.7 and RedHat.Podman 5.8.10 (installer hashes verified by winget); podman machine init --cpus 4 --memory 6144 --disk-size 60 (rootless default), start; fresh depth-1 clone; Git Bash: setup.sh --engine podman --mock-ollama --force, run hidden. Docker Desktop stayed installed (it keeps the default Docker pipe); the compose provider was its docker-compose.exe v5.6.1. Machine stopped afterwards.

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Run 1 (main): gencert refused: the VM cannot map Git Bash's uid 197609. Run 2 (no --user): chmod refused on the shared D: drive (9p drvfs, every file 0777). Run 3 (5db8915c): certificates, all image builds, volumes and networks OK; containers failed to start: crun cannot write memory.max. In the VM the processes sit in a non-systemd cgroup with no controllers (cgroupfs, controllers []).

passed 0, failed 1, skipped not counted; duration 330.0 s.

## Failures and analysis

The stack did not start on the WSL machine: rootless Podman there cannot apply the stack's memory/pids/cpu limits. Response: setup now refuses such an engine up front (exit 3; not yet re-run on the PC). The two other failures were fixed and verified by the next run. Desktop app on Podman not tried, since the stack never started.

## Verdict: fail

No reason recorded.

## How to reproduce

Install Podman Desktop + Podman (winget), podman machine init/start, then from Git Bash in deploy/volunteer: bash setup.sh --engine podman --mock-ollama --force

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/pc-podman-runs.md`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-22_195800Z_container-engine_78d5d2e`
