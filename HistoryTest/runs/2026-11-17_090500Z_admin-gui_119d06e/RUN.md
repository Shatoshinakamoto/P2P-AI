# 2026-11-17_090500Z_admin-gui_119d06e — Admin GUI B+C on Windows: two Go gateways on real Redis, allow-list on Go and Rust (D failed to launch Edge)

- **Date (UTC) / duration:** 2026-11-17T09:05:00Z / not recorded
- **Requested by / task or thread:** Run admin checks, soak and real-model tests
- **Commit / branch / PR:** 119d06e / claude/project-thread-pz0e6b
- **Area / components under test:** admin-gui (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Checklist batch5 sections B and C on the Windows PC with real binaries and a digest-pinned Redis container; section D attempted.

## How it was run

adm3-run.cmd: scripts/admin_replicas_e2e.py --redis docker --rust --browser --python (119d06e tree)

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\adm\logs3` on 2026-11-17T09:15:04Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

B 18/18 pass + 1 skip (owner-only mode bits are not used on Windows; the run folder's NTFS ACLs protect the file). C 10/10 pass on Go and Rust. D 0/2: Playwright could not find msedge because the child environment pointed LOCALAPPDATA at the work folder; fixed in 3a5ed45 (PROGRAMFILES passed), re-run as adm4.

passed 28, failed 2, skipped 1.

## Failures and analysis

D: browser launch, harness only.

## Verdict: partial

No reason recorded.

## How to reproduce

Check out commit `119d06e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/adm3-bc/bcd.txt`: log of the run
- `logs/adm3-bc/bcd/go-bad.log`: log of the run
- `logs/adm3-bc/bcd/go-foreign.log`: log of the run
- `logs/adm3-bc/bcd/go-loopback.log`: log of the run
- `logs/adm3-bc/bcd/gw-a.log`: log of the run
- `logs/adm3-bc/bcd/gw-b.log`: log of the run
- `logs/adm3-bc/bcd/node-gw-a.log`: log of the run
- `logs/adm3-bc/bcd/node-gw-b.log`: log of the run
- `logs/adm3-bc/bcd/phone-go.log`: log of the run
- `logs/adm3-bc/bcd/python-gw.log`: log of the run
- `logs/adm3-bc/bcd/rust-bad.log`: log of the run
- `logs/adm3-bc/bcd/rust-foreign.log`: log of the run
- `logs/adm3-bc/bcd/rust-loopback.log`: log of the run
- `logs/adm3-bc/venv.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_090500Z_admin-gui_119d06e`
