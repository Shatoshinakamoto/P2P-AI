# 2026-11-16_144948Z_desktop_e7d43f8 — Desktop app on Windows: Check this computer shows Docker and Ollama (dk13)

- **Date (UTC) / duration:** 2026-11-16T14:49:48Z / not recorded
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** e7d43f8d / claude/project-thread-ewve7w
- **Area / components under test:** desktop (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

The new host check: the window says whether Docker's engine runs and whether a local Ollama answers on 127.0.0.1:11434, before Set up.

## How it was run

Source tarball of e7d43f8d built on the Windows PC by dk13-build.cmd: npm ci, type check, view tests, clippy, shell tests, core tests, refused plain release, release build. Then the release exe was opened and the line under Setup folder read by screen zoom; ground truth from 'docker version' and GET /api/version.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All build steps exit 0 (core tests incl. host_check 2/2, shell tests 4/4, plain release refused with 101 as designed). Window line: 'Docker 29.9.2 is running. Ollama 0.40.16 is on this computer; a node uses it first.' matching docker version 29.9.2 and Ollama 0.40.16. No containers started; the user's Ollama untouched.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `e7d43f8d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dk13-host-line.jpg`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk13.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_144948Z_desktop_e7d43f8`
