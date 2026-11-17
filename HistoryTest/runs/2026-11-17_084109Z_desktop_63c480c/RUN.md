# 2026-11-17_084109Z_desktop_63c480c — Desktop app: Sign-ins and keys and the wider .env read-back (core, shell, UI smoke)

- **Date (UTC) / duration:** 2026-11-17T08:41:09Z / 19.9 s
- **Requested by / task or thread:** desktop thread, Pheonix's env visibility ask
- **Commit / branch / PR:** 63c480ce7d967e3d97b048f147ac5facd9b00e33 (plus uncommitted changes) / claude/project-thread-1y6zcp
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

Pheonix's ask of 2026-11-17: the values setup makes (website admin e-mail and password, admin key, enrollment token, Windows VM password, addresses) must be visible in the app. Core setup_info (listing without values; reading one allow-listed secret, refusing paths, links, large or non-printable files and the never-shown keys), current.rs reading back the website, its e-mail and the Windows choices, the Tauri commands, and the UI smoke (masked until Show, Hide drops it, Copy reaches the clipboard, hostile text stays text, never-shown keys have no Show).

## How it was run

core: cargo fmt --check, clippy -D warnings, cargo test; app/src-tauri: cargo fmt --check, clippy -D warnings; app: tsc --noEmit, npm test, vite build, npm run ui-smoke; set -e so any failure fails the run.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 16, failed 0, skipped 0 (packages); exit code 0; duration 19.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `63c480ce7d96` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/SetupDetails.tsx`: test project as it was given to the test
- `projects/input/current.rs`: test project as it was given to the test
- `projects/input/setup_info.rs`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084109Z_desktop_63c480c`
