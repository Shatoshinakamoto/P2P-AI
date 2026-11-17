# 2026-11-17_065559Z_tandemforge_86330e2 — TandemForge missions on a real gateway, Go node and sandbox runner (C4c)

- **Date (UTC) / duration:** 2026-11-17T06:55:59Z / 11.7 s
- **Requested by / task or thread:** client-discovery-C4c
- **Commit / branch / PR:** 86330e2 / TandemForge:claude/project-thread-c44h2m (test harness at cb5d6b7f)
- **Area / components under test:** tandemforge (e2e test)
- **Machine:** cloud container

## What was tested and why

TandemForge 86330e2 gateway mission client against this checkout's Go gateway, Go node and sandbox runner (image sha256:d0a38c1f09b9771fc06a2cc82f99a86ba05dd8b03bca3a9a31bba62cfc36efac, built from deploy/Dockerfile.sandbox with a mirror.gcr.io registry mirror after Docker Hub answered 429), scripted test-only model.

## How it was run

scripts/tandemforge_gateway_mission_e2e.py --tandemforge <TandemForge checkout> --python <scratch venv> --no-build; Docker daemon started in the cloud container.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 11.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `86330e2` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_065559Z_tandemforge_86330e2`
