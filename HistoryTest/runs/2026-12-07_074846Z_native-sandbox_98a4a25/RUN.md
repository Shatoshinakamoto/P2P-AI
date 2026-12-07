# 2026-12-07_074846Z_native-sandbox_98a4a25 — PR 673 re-check after merging main (PRs 669-672): packs, runner wiring, desktop, setup bundle

- **Date (UTC) / duration:** 2026-12-07T07:48:46Z / 51.2 s
- **Requested by / task or thread:** native sandbox thread
- **Commit / branch / PR:** 98a4a25c26ebf7aee9d6d413f54c844dabc5be7d / not recorded
- **Area / components under test:** native-sandbox (unit test)
- **Machine:** cloud container

## What was tested and why

NB5 toolchain packs after main moved (PRs 669-672 merged). Cloud evidence for the merge (cloud-first rule 2026-12-07).

## How it was run

sh /tmp/nb5-tests.sh (same as run 2026-12-07_070851Z)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 9, failed 0, skipped 0 (tests); exit code 0; duration 51.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `98a4a25c26eb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_074846Z_native-sandbox_98a4a25`
