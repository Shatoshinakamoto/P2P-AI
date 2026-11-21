# 2026-11-21_203457Z_tandemforge-cluster-dry-run-ui_94f7574 — TandemForge dry run click-through after R1c (regression)

- **Date (UTC) / duration:** 2026-11-21T20:34:57Z / 11.8 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 94f7574 / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-cluster-dry-run-ui (e2e test)
- **Machine:** cloud container

## What was tested and why

Runs the designer's dry run on a seeded cluster: five steps in flow order, the checks command, a why-this-model list for each role step, the nothing-was-run note; the button is disabled while the design has errors; axe WCAG 2.2 A/AA scan of the designer with the dry run open in dark and light themes. Ollama is not running in the container, so the automatic picks say they cannot be shown (the picking rules are covered by unit tests).

## How it was run

Backend server.py with an in-memory seeded database on 127.0.0.1:8799 serving the built UI; Playwright Chromium runs dryrun-ui.mjs (saved under artifacts).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 0; exit code 0; duration 11.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `94f7574` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dryrun-ui.mjs`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/output/dry-run.png`: finished project after the run
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_203457Z_tandemforge-cluster-dry-run-ui_94f7574`
