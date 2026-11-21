# 2026-11-21_195758Z_tandemforge-sandbox-ui_61646df — R2 mission-check sandbox line and switch, with WCAG scan

- **Date (UTC) / duration:** 2026-11-21T19:57:58Z / 8.9 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 61646df / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-sandbox-ui (e2e test)
- **Machine:** cloud container

## What was tested and why

Auto Pilot's Missions list says checks run in the OS sandbox, the switch turns it off (saved, line changes to 'process limits only (switched off in Auto Pilot)') and on again; axe-core WCAG 2.2 A/AA scan of that view in both themes.

## How it was run

Backend on 127.0.0.1:8799 run by an ordinary (non-root) user so the sandbox self-test can pass, built UI, in-memory database, demo seed, temporary P2P-AI node folder, model warm-up off. node sandbox-ui.mjs (Playwright Chromium); script in artifacts/.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 7, failed 0, skipped 0 (packages); exit code 0; duration 8.9 s.

## Failures and analysis

An earlier, unrecorded iteration of this script at 7b74f03 found one dark-theme contrast problem: the primary button's hover colour gave white text 3.67:1 (the pointer rested on the clicked Missions button). Fixed in 61646df (hover one shade darker); this run is after the fix.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `61646df` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/check-sandbox-off.png`: other evidence
- `artifacts/check-sandbox-on.png`: other evidence
- `artifacts/sandbox-ui.mjs`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_195758Z_tandemforge-sandbox-ui_61646df`
