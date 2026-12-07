# 2026-12-06_122702Z_nativebox_f082615 — NB0 spike: Microsoft MXC ProcessContainer (mxc-sdk 1.2.0) confinement on the Windows PC

- **Date (UTC) / duration:** 2026-12-06T12:27:02Z / 30.0 s
- **Requested by / task or thread:** native sandbox build thread (NB0 spike)
- **Commit / branch / PR:** f0826153835d883efec9107ba2e87bdda2e102e4 / claude/project-thread-tzb64y
- **Area / components under test:** nativebox (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

Before choosing MXC for windows-mxc: does mxc-sdk 1.2.0 base-container on Windows 11 run a command, allow workspace writes, deny outside writes, deny reads of a denied path, and block loopback and outbound network?

## How it was run

A throwaway Rust program outside the repo (D:\p2p-ai-ci\mxc-spike, mxc-sdk =1.2.0, MSVC, MXC_TELEMETRY_COMPONENT_PATH empty). Log trimmed to the run section (the build section held local paths); stdout/stderr lines kept, empty ones dropped.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

6/6 checks pass; tier base-container; home folder not listable; python on PATH did not start inside the container (timed out), so toolchains need packs (NB5).

passed 6, failed 0, skipped not counted; duration 30.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Superseded by the Go MXC tests; see the NB3 run.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/mxc-spike-run.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_122702Z_nativebox_f082615`
