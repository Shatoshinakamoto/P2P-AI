# 2026-11-16_024900Z_desktop_5a1cb4b — Gateway view: write a join file from a real gateway and import it back (dk7)

- **Date (UTC) / duration:** 2026-11-16T02:49:00Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 5a1cb4bd / claude/project-thread-ewve7w
- **Area / components under test:** desktop (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Build the app with the join file writer, set up a real gateway-only volunteer stack, write a join file in the window, check it against the gateway's own files, import it in the Node view and preview the node command.

## How it was run

dk7-build.cmd (npm ci, check, tests, clippy, cargo test, plain release refused, npm run release); dk7-gateway.sh (setup.sh --role gateway --public-host gw7.example.test, Compose project p2p-volunteer in D:\p2p-ai-ci\dk7); then screen control: Gateway view, Write join file to D:\p2p-ai-ci\dk7\alice.p2pjoin (24 h), write again to the same name, Node view Import, Show command; PowerShell compares the file's fields with the setup folder without printing the token; docker compose down; the imported token and CA copies and alice.p2pjoin deleted.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Build: all steps exit 0; plain cargo build --release refused (101, intended). Gateway setup: exit 0, isolation probe isolated, gateway healthy, .env has P2P_PUBLIC_HOST=gw7.example.test. Join file: format p2p-join/1, id volunteer-gw, url https://gw7.example.test:8090, pin ecf648cb...29f7 equal to the pin setup.sh printed, public key, token and CA equal to the setup folder's files, valid 24 h. Writing the same name again: 'a file with that name exists already; choose a new name'. Import in the Node view filled gateway id, address, public key, token file, CA file and pin; Show command: setup.sh --role node --gateway-url https://gw7.example.test:8090 --pubkey ... --token-file <app folder>\enroll_token --ca-file <app folder>\gateway-ca.pem --pin ecf648cb...

passed 6, failed 1, skipped not counted.

## Failures and analysis

One view bug: sections with the hidden attribute still showed (CSS section{display:flex} beats [hidden]), so the join file import appeared in the Gateway view and the join file box in the Node view. Fixed in a5008bea, checked in dk8. Also noted: on D:\ the written file inherits the folder's access list (Everyone: FullControl); Windows files are not made owner-only, as documented; the view tells the operator to save it privately.

## Verdict: partial

No reason recorded.

## How to reproduce

Copy dk7-src-5a1cb4bd.tar.gz (git archive of 5a1cb4bd) to D:\p2p-ai-ci, run dk7-build.cmd then Git Bash dk7-gateway.sh, then the window steps above.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dk7-build.cmd`: other evidence
- `artifacts/dk7-gateway.sh`: other evidence
- `artifacts/dk7-join-file-written.jpg`: other evidence
- `artifacts/dk7-no-overwrite.jpg`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk7-gateway.log`: log of the run
- `logs/dk7.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_024900Z_desktop_5a1cb4b`
