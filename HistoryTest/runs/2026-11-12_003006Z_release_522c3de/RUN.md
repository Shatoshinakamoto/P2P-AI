# 2026-11-12_003006Z_release_522c3de — release.py peer-gateway archive with web app images

- **Date (UTC) / duration:** 2026-11-12T00:30:06Z / 0.3 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** 522c3de72eab0d88122daf0c5077c1ef8f366bd5 / claude/project-thread-gz8gbn
- **Area / components under test:** release (unit test)
- **Machine:** cloud container

## What was tested and why

release.py tests incl. peer-gateway RELEASE-IMAGES.env web/ingress and README web step

## How it was run

python3 -I scripts/test_release.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 30, failed 0, skipped 0; exit code 0; duration 0.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `522c3de72eab` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_003006Z_release_522c3de`
