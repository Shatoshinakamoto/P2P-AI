# 2026-11-17_075711Z_desktop_b34c26b — Missions and Experimental controls in the real app window on the PC (dk20)

- **Date (UTC) / duration:** 2026-11-17T07:57:11Z / not recorded
- **Requested by / task or thread:** desktop admin port thread, step 4 PC check
- **Commit / branch / PR:** b34c26b1 / #542
- **Area / components under test:** desktop (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

Admin port step 4 in the real Windows window against a real Go gateway over TLS on loopback: Pause, Resume and Stop of a mission, Switch every mission off and on, Pause and Resume idle evaluations; each must ask first and the gateway must log the change.

## How it was run

dk20-gw.cmd starts the gateway at 127.0.0.1:18443 with auto-improve and self-training on (test certificates, test admin key); dk20-seed.exe makes a user key, a project and one improve mission (its second mission is refused with 409 mission_exists, as the gateway allows one per project). The app opened the test setup folder; each control was clicked, the confirm dialog read and accepted, and the page and the gateway log checked. Dossier was not testable: an improve mission has none. Screenshots are crops of the app window only.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

7 of 7 actions passed: pause (paused_by_user), resume (running), stop (stopped_by_user), missions off (0 stopped, as the mission had already stopped), missions on, idle evaluations paused and resumed. Every action showed its confirm dialog first and a notice after; the gateway log has each route with status 200 and the Audit log page lists the four admin-route changes.

passed 7, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `b34c26b1` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/shots/2-paused.jpg`: other evidence
- `artifacts/shots/3-resumed.jpg`: other evidence
- `artifacts/shots/4-stopped.jpg`: other evidence
- `artifacts/shots/5-missions-off.jpg`: other evidence
- `artifacts/shots/6-idle-paused.jpg`: other evidence
- `artifacts/shots/7-idle-resumed.jpg`: other evidence
- `artifacts/shots/8-audit.jpg`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk20-gw.txt`: log of the run
- `logs/dk20-seed.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/dk20-seed.go`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_075711Z_desktop_b34c26b`
