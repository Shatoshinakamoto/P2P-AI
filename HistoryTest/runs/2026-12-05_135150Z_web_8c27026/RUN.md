# 2026-12-05_135150Z_web_8c27026 — Web typecheck + lint after licence-panel apostrophe fix

- **Date (UTC) / duration:** 2026-12-05T13:51:50Z / 8.2 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 8c270260aafe58a054520a5eb2cfc31b2393ab85 (plus uncommitted changes) / PR 656
- **Area / components under test:** web (unit test)
- **Machine:** cloud container

## What was tested and why

P2P-AI-Web typecheck and eslint; the PC test-all run on 8c270260 failed on react/no-unescaped-entities in licence-panel.tsx:131 (from main commit 5a1e85f6)

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 8.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `8c270260aafe` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_135150Z_web_8c27026`
