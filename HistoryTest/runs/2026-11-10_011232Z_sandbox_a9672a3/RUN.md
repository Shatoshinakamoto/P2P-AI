# 2026-11-10_011232Z_sandbox_a9672a3 — Dev sandbox images ship npm 11.21.2 (PR #164)

- **Date (UTC) / duration:** 2026-11-10T01:12:32Z / 296.0 s
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** a9672a3bda491e3e79739000aeb5ba8879b3b8a0 / not recorded
- **Area / components under test:** sandbox (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Rebuild the dev-core sandbox images and check node, npm and corepack versions and that npm init works inside them.

## How it was run

Windows PC, Docker Desktop, release.py build of the dev images, then node -v, npm -v, corepack -v, npm init in each image.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T09:21:06Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Each image: node v22.23.4, npm 11.21.2, corepack 9.2.0, npm-init-ok.

passed not counted, failed not counted, skipped not counted; duration 296.0 s.

## Failures and analysis

None.

## Verdict: pass

Versions as pinned.

## How to reproduce

Check out commit `a9672a3bda49` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/npm/npm-clone.log`: log of the run
- `logs/npm/npm-done.txt`: log of the run
- `logs/npm/npm-rel.log`: log of the run
- `logs/npm/npm-sha.txt`: log of the run
- `logs/npm/npm-tools.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-10_011232Z_sandbox_a9672a3`
