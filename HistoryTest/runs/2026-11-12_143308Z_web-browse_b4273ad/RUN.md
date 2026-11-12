# 2026-11-12_143308Z_web-browse_b4273ad — Browser image web_browse and web_fetch checks, egress mode open (PC Docker)

- **Date (UTC) / duration:** 2026-11-12T14:33:08Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** b4273ad / not recorded
- **Area / components under test:** web-browse (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Run the browser-image web-check (deploy/compose.egress.browser.yml) with P2P_EGRESS_MODE=open on the PC.

## How it was run

docker compose -f deploy/compose.egress.yml -f deploy/compose.egress.browser.yml --profile web up --build --abort-on-container-exit --exit-code-from web-check; then down -v.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd21-b4273ad` on 2026-11-12T14:33:08Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All web_browse checks passed (snapshot with references, click stopping at another host, Google hosts refused:host_blocked, replay and argument refusals).

passed 35, failed 3, skipped not counted.

## Failures and analysis

Three web_fetch checks to docs.python.org fail: 'an allowed page arrives as text with a title', 'its links are absolute http(s) addresses', 'a redirect on the same site is followed'. Runner reports outcome=unreachable although the egress proxy CONNECT succeeded (about 4.8 kB down). Unverified hypothesis: the browser image lacks CA certificates or the Go fetch client rejects TLS. Likely product/image fault, not test setup.

## Verdict: partial

Browser checks pass; three web_fetch checks fail.

## How to reproduce

Run run-rd21.cmd steps for browser open mode, or the compose command above.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd21-browser-open.log`: log of the run
- `logs/rd21-down-open.log`: log of the run
- `logs/rd21-egress-open.log`: log of the run
- `logs/rd21-env.log`: log of the run
- `logs/rd21-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_143308Z_web-browse_b4273ad`
