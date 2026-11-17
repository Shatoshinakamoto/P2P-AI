# 2026-11-17_062139Z_desktop_17b2e9e-3 — PC window check of the Federation page against a real hub and member gateway

- **Date (UTC) / duration:** 2026-11-17T06:21:39Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 17b2e9e / PR #533
- **Area / components under test:** desktop (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

The real Windows app (p2p-desktop.exe built at 17b2e9e) driven on screen against a throwaway Go hub (dk19-hub, 127.0.0.1:18443, member listener 18444). Made cluster eu-west, wrote a join token file with the app, started a real member gateway with that file, approved it, moved it to eu-west, revoked it, then deleted the emptied cluster.

## How it was run

Computer use on the PC; hub and member started hidden with dk19-hub.cmd and dk19-member.cmd; throwaway CA, keys and admin key in D:\p2p-ai-ci\dk19 (never printed). Screenshots are zooms of the app window only.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Every write reached the hub and shows in its audit log: cluster_created, token_created, member_joined (pending), member_approved trust=trusted, member_moved cluster=eu-west, member_revoked (its token shown revoked), cluster_deleted. Member log: joined, then enrollment_refused after revoke. Every change asked first.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Two UI bugs: (1) a waiting member the hub already reports as public had no Approve button while the level was public; worked around by picking trusted. (2) The Join tokens count stayed at 0 after writing a token file until the next refresh. Both fixed in e05a099 and covered by the smoke test (run 2026-11-17_062005Z_desktop_e05a099).

## Verdict: partial

No reason recorded.

## How to reproduce

Check out commit `17b2e9e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/01-hub-empty.jpg`: other evidence
- `artifacts/02-cluster-made.jpg`: other evidence
- `artifacts/03-cluster-listed.jpg`: other evidence
- `artifacts/04-cluster-listed-2.jpg`: other evidence
- `artifacts/05-token-written-member-waiting.jpg`: other evidence
- `artifacts/06-level-trusted-approve-shown.jpg`: other evidence
- `artifacts/07-member-trusted.jpg`: other evidence
- `artifacts/08-member-moved-token-used.jpg`: other evidence
- `artifacts/09-member-revoked-token-revoked.jpg`: other evidence
- `artifacts/10-cluster-deleted.jpg`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk19-hub.txt`: log of the run
- `logs/dk19-member.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_062139Z_desktop_17b2e9e-3`
