# 2026-11-17_091427Z_admin-gui_3a5ed45 — Admin page at 390 px on Windows (D), attempt 2: Edge closed at launch

- **Date (UTC) / duration:** 2026-11-17T09:14:27Z / not recorded
- **Requested by / task or thread:** Run admin checks, soak and real-model tests
- **Commit / branch / PR:** 3a5ed45 / claude/project-thread-pz0e6b
- **Area / components under test:** admin-gui (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Section D only (--sections '' --browser --python) with headless Edge through playwright-core.

## How it was run

adm4-run.cmd (admin_replicas_e2e.py 3a5ed45 copied over the 119d06e tree)

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\adm\logs4` on 2026-11-17T12:42:57Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

0/2: Edge was found but closed at launch with the minimal child environment. Harness issue; fixed in ac649a2 (on Windows the browser check gets the caller's environment minus credential-named variables).

passed 0, failed 2, skipped not counted.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `3a5ed45` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/adm4-d/bcd.txt`: log of the run
- `logs/adm4-d/bcd/phone-go.log`: log of the run
- `logs/adm4-d/copy.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091427Z_admin-gui_3a5ed45`
