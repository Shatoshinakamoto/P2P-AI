# 2026-11-12_154958Z_hub-site_0aa31a1 — p2p.py docker-hub-site (PC Docker, main 0aa31a1)

- **Date (UTC) / duration:** 2026-11-12T15:49:58Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 0aa31a1 / not recorded
- **Area / components under test:** hub-site (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Federation stack (hub and two members) plus the Federation Hub site, built from the Dockerfiles on Docker Desktop.

## How it was run

python scripts/p2p.py docker-hub-site --logs D:/p2p-ai-ci/results/hubsite

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd25-0aa31a1` on 2026-11-12T15:49:58Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All phases passed (13, 7, 12, 13, 16 checks; 61 PASS lines), rc=0. Older version than the 55-check one on f77e541; re-run planned.

passed 61, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

python scripts/p2p.py docker-hub-site --logs <dir>

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd25-composels-after.log`: log of the run
- `logs/rd25-composels-before-hub.log`: log of the run
- `logs/rd25-hubsite-containers.log`: log of the run
- `logs/rd25-hubsite.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_154958Z_hub-site_0aa31a1`
