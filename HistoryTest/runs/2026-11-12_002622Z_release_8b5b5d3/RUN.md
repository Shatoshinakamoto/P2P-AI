# 2026-11-12_002622Z_release_8b5b5d3 — Peer-node setup reads RELEASE-IMAGES.env

- **Date (UTC) / duration:** 2026-11-12T00:26:22Z / 1.2 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** 8b5b5d30b68337f32a8a3b0a9180bd66bbe879ec / claude/project-thread-gz8gbn
- **Area / components under test:** release (unit test)
- **Machine:** cloud container

## What was tested and why

setup.sh release-archive images, extra-OS digests, hostile values ignored, silent-exit fix

## How it was run

python3 -I scripts/test_setup_images.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 10, failed 0, skipped 0; exit code 0; duration 1.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `8b5b5d30b683` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_002622Z_release_8b5b5d3`
