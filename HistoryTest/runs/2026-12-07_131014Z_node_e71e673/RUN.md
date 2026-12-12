# 2026-12-07_131014Z_node_e71e673 — Go node suite with ADR-062 media jobs

- **Date (UTC) / duration:** 2026-12-07T13:10:14Z / 55.9 s
- **Requested by / task or thread:** claude-thread
- **Commit / branch / PR:** e71e6730767a8c681f14778c0328f304bf708215 (plus uncommitted changes) / claude/project-thread-3srx2a
- **Area / components under test:** node (unit test)
- **Machine:** cloud container

## What was tested and why

go vet and every Go node package test after adding media_job (media_job.go, media_gate.go, media_mark.go): config, field checks, signing key parser, media capability, image/speech/music against a fake NEXUS runtime that signs marks, node gate, refused outputs, runtime code mapping, cancel, media off

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 16, failed 0, skipped 7 (packages); exit code 0; duration 55.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `e71e6730767a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_131014Z_node_e71e673`
