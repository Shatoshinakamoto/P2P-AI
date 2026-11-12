# 2026-11-12_161345Z_hub-site_f7c62a2 — p2p.py docker-hub-site with discovery directory (PC Docker, main f7c62a2)

- **Date (UTC) / duration:** 2026-11-12T16:13:45Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** f7c62a2 / not recorded
- **Area / components under test:** hub-site (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Federation stack plus Federation Hub site and discovery directory, built from the Dockerfiles on Docker Desktop.

## How it was run

python scripts/p2p.py docker-hub-site --logs D:/p2p-ai-ci/results/hubsite26

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd26-f7c62a2` on 2026-11-12T16:13:45Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All phases passed: 13, 7, 12, 13, 23 checks (68 PASS lines), rc=0.

passed 68, failed 0, skipped not counted.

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
- `logs/rd26-composels-after.log`: log of the run
- `logs/rd26-composels-before.log`: log of the run
- `logs/rd26-hubsite-containers.log`: log of the run
- `logs/rd26-hubsite.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_161345Z_hub-site_f7c62a2`
