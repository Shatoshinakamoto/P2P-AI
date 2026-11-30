# 2026-11-30_125536Z_local-ci-pr639_199c57a — PC local-ci on PR 639 after merging main (PR 638)

- **Date (UTC) / duration:** 2026-11-30T12:55:36Z / 932.0 s
- **Requested by / task or thread:** universal sandbox thread
- **Commit / branch / PR:** 199c57af9cabbc703f2a05779d19dfeac425bf1e / PR 639
- **Area / components under test:** local-ci-pr639 (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Full local-ci on the PC for PR 639 head 199c57af: the universal image gitleaks fix merged with main, which now holds PR 638 (Codex Windows sandbox). Needed before the merge.

## How it was run

The PC local-ci runner picked up the head and ran test-all, desktop, volunteer-setup-ps1 and scripts on Windows.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

4 of 4 checks passed: test-all 12m14s, desktop 3m03s, volunteer-setup-ps1 10s, scripts 5s.

passed 4, failed 0, skipped not counted; duration 932.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Push a commit to a PR branch; the PC local-ci posts local-ci/* statuses.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/desktop.log`: log of the run
- `logs/scripts.log`: log of the run
- `logs/test-all.log`: log of the run
- `logs/volunteer-setup-ps1.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_125536Z_local-ci-pr639_199c57a`
