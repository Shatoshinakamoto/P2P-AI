# 2026-11-17_091600Z_admin-gui_ac649a2 — Admin page at 390 px on Windows (D) in headless Edge: layout and tabs pass, one browser-level 404 each

- **Date (UTC) / duration:** 2026-11-17T09:16:00Z / not recorded
- **Requested by / task or thread:** Run admin checks, soak and real-model tests
- **Commit / branch / PR:** ac649a2 / claude/project-thread-pz0e6b
- **Area / components under test:** admin-gui (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Checklist batch5 section D on the Windows PC: Go gateway with two replicas on Redis and the Python gateway's shared page, 390 px, headless Edge.

## How it was run

adm5-run.cmd: admin_replicas_e2e.py --redis docker --sections '' --browser --python (ac649a2)

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\adm\logs5` on 2026-11-17T12:42:58Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Go 8/9, Python 7/8. Pass: connect, 168 hourly bars, busiest keys, audit table, Replica column only with Redis, Data tab lists projects (Go), no horizontal scroll on 12 (Go) and 6 (Python) tabs, Disconnect clears the key. Fail: each page logged one extra 'Failed to load resource: 404' that the page's own request listener did not see, so it was a browser-initiated request, most likely /favicon.ico (Edge asks for it; the Linux headless shell does not). Not a page script error and not a layout issue.

passed 15, failed 2, skipped not counted.

## Failures and analysis

One browser-level 404 console line per page (likely favicon). Follow-up: give the admin page an icon link so no browser asks for /favicon.ico.

## Verdict: partial

No reason recorded.

## How to reproduce

Check out commit `ac649a2` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/adm5-d/bcd.txt`: log of the run
- `logs/adm5-d/bcd/phone-go.log`: log of the run
- `logs/adm5-d/bcd/phone-python.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091600Z_admin-gui_ac649a2`
