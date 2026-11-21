# 2026-11-21_211957Z_tandemforge-policies-ui_833c85f — TandemForge R1 policies click-through and WCAG scan

- **Date (UTC) / duration:** 2026-11-21T21:19:57Z / 8.7 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 833c85f / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-policies-ui (e2e test)
- **Machine:** cloud container

## What was tested and why

Agent Clusters > Mission rules and risk tiers: three built-in tiers that can't be changed; copy High risk into a tier of your own and untick a rule; set a cluster's own rules (cap 5, two protected paths typed line by line); pick the tier in Project settings and see the combined rules in effect; a mission that breaks them is refused (409, every reason); axe WCAG 2.2 A/AA scans of the panel with the form open and of Project settings, dark and light.

## How it was run

Backend server.py with an in-memory seeded database on 127.0.0.1:8799 serving the built UI; Playwright Chromium runs policies-ui.mjs (saved under artifacts).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 0; exit code 0; duration 8.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `833c85f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/policies-ui.mjs`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/output/policies-panel.png`: finished project after the run
- `projects/output/rules-in-effect.png`: finished project after the run
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_211957Z_tandemforge-policies-ui_833c85f`
