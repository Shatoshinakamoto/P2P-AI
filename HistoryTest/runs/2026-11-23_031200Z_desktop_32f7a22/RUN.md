# 2026-11-23_031200Z_desktop_32f7a22 — OSV check of the desktop shell's crates after adding keyring 4.2.0

- **Date (UTC) / duration:** 2026-11-23T03:12:00Z / not recorded
- **Requested by / task or thread:** P2P-AI rank 4 A3 desktop sign-in
- **Commit / branch / PR:** 32f7a22455f9962283a836495732aae33210846a / claude/project-thread-2jylpu
- **Area / components under test:** desktop (scan test)
- **Machine:** cloud container

## What was tested and why

Live advisory lookup (OSV.dev, which includes RustSec and GitHub advisories) for all 512 locked crates, 68 of them new through keyring 4.2.0.

## How it was run

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

No vulnerabilities. Six informational advisories: new through keyring's Linux Secret Service store: RUSTSEC-2026-0370 zvariant, RUSTSEC-2026-0371 zbus_names, RUSTSEC-2026-0372 zvariant_derive (all unmaintained: merged into zbus 6; keyring's store is on zbus 5.19.0). Already present before: RUSTSEC-2026-0543 chrono (unmaintained), RUSTSEC-2024-0429 glib 0.18.5 (unsound iterator, Tauri GTK stack, already ignored in CI), RUSTSEC-2024-0370 proc-macro-error (unmaintained, already ignored in CI). Same accepted risk as the IDE (its SECURITY-LOG).

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Same querybatch against the lockfile; or cargo audit in P2P-AI-Desktop/app/src-tauri

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/osv-results.json`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_031200Z_desktop_32f7a22`
