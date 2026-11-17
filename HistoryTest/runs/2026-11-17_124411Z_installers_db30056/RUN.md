# 2026-11-17_124411Z_installers_db30056 — First PC run: installer build (Windows ok, Linux builder failed) and GHCR test publish (pushed, signing failed)

- **Date (UTC) / duration:** 2026-11-17T12:44:11Z / 0.0 s
- **Requested by / task or thread:** ship-signed-installers
- **Commit / branch / PR:** db30056 / 564
- **Area / components under test:** installers (build test)
- **Machine:** user PC (Windows)

## What was tested and why

First real run of release-pc.ps1 build and publish on the Windows PC

## How it was run

release-pc.ps1 -Stage build -AllowDirty -Root D:/p2p-ai-ci/rel-apps (Remote Control, hidden); -Stage publish -AllowDirty by the owner

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Desktop Windows NSIS+MSI built; desktop Linux failed (Rust 1.88 < 1.90); IDE not built; publish pushed an unsigned test gateway image

passed 1, failed 2, skipped not counted; exit code 0; duration 0.0 s.

## Failures and analysis

Linux builder Rust too old; cosign passphrase did not decrypt the key after the push

## Verdict: fail

The command ended with exit code 0.

## How to reproduce

Check out commit `db30056` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/pc-report.txt`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_124411Z_installers_db30056`
