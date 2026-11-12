# 2026-11-12_145808Z_web-browse_2670af5 — Browser image with CA bundle, web_browse and web_fetch, egress mode open (PC Docker, re-run of rd21)

- **Date (UTC) / duration:** 2026-11-12T14:58:08Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 2670af5 / not recorded
- **Area / components under test:** web-browse (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-run of rd21 after #411 gave the browser image a CA bundle; the three docs.python.org web_fetch checks failed before.

## How it was run

docker compose -f deploy/compose.egress.yml -f deploy/compose.egress.browser.yml --profile web up --build --abort-on-container-exit --exit-code-from web-check, then down -v.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd23-2670af5` on 2026-11-12T14:58:08Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

38 ok, 0 FAIL, rc=0.

passed 38, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Same compose command; P2P_EGRESS_MODE=open for open mode.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd23-browser-open.log`: log of the run
- `logs/rd23-down-open.log`: log of the run
- `logs/rd23-egress-open.log`: log of the run
- `logs/rd23-env.log`: log of the run
- `logs/rd23-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_145808Z_web-browse_2670af5`
