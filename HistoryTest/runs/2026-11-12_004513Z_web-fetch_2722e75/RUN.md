# 2026-11-12_004513Z_web-fetch_2722e75 — Web fetch gateway tests and web-e2e on the main stack in docs and open mode

- **Date (UTC) / duration:** 2026-11-12T00:45:13Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 2722e7518a15567eb087fbe8bc67b993b4e1ea60 / not recorded
- **Area / components under test:** web-fetch (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Gateway web_fetch tests on Windows and the whole-chain web-e2e check on Windows Docker Desktop with the unmodified Dockerfiles.

## How it was run

Windows PC, compose project rd7web with profile web and webtest, open mode with SMOKE_WEB_PRIVATE_URL=https://192.168.1.1.nip.io/, no model.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T02:17:10Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Gateway web tests pass (14 test PASS lines); web-e2e docs mode 22/22 and open mode 22/22 (agent run with approval skipped because no model); gateway log has no docs.python.org line (leak logs empty).

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None.

## Verdict: pass

All checks passed.

## How to reproduce

Check out commit `2722e7518a15` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/web/rd7-gw-webnav.log`: log of the run
- `logs/web/rd7-img-web.log`: log of the run
- `logs/web/rd7-web-docs-down.log`: log of the run
- `logs/web/rd7-web-docs-gwlog.log`: log of the run
- `logs/web/rd7-web-docs-leak.log`: log of the run
- `logs/web/rd7-web-docs-up.log`: log of the run
- `logs/web/rd7-web-docs.log`: log of the run
- `logs/web/rd7-web-open-down.log`: log of the run
- `logs/web/rd7-web-open-gwlog.log`: log of the run
- `logs/web/rd7-web-open-leak.log`: log of the run
- `logs/web/rd7-web-open-up.log`: log of the run
- `logs/web/rd7-web-open.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 4 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_004513Z_web-fetch_2722e75`
