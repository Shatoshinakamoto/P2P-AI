# 2026-11-21_203531Z_tandemforge-cluster-templates-ui_94f7574 — TandemForge R1c templates and saved versions click-through and WCAG scan

- **Date (UTC) / duration:** 2026-11-21T20:35:31Z / 14.7 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 94f7574 / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-cluster-templates-ui (e2e test)
- **Machine:** cloud container

## What was tested and why

Loads the Quick fixes template into a seeded cluster's designer (4 steps, unsaved), saves it (cluster mode becomes approve once), saves a second edit, sees both versions newest first, goes back to version 1 (unsaved edit); axe WCAG 2.2 A/AA scan of the designer in dark and light themes.

## How it was run

Same backend; Playwright Chromium runs templates-ui.mjs (saved under artifacts).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 10, failed 0, skipped 0; exit code 0; duration 14.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `94f7574` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/templates-ui.mjs`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/output/designer-canvas-after.png`: finished project after the run
- `projects/output/designer-canvas-light.png`: finished project after the run
- `projects/output/designer-canvas.png`: finished project after the run
- `projects/output/designer-form-error.png`: finished project after the run
- `projects/output/designer-form-saved.png`: finished project after the run
- `projects/output/dry-run.png`: finished project after the run
- `projects/output/start-from.png`: finished project after the run
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_203531Z_tandemforge-cluster-templates-ui_94f7574`
