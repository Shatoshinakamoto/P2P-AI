# 2026-12-06_145843Z_gateway_4272f38 — PC local-ci 4/4 on PR 662 (agent-run affinity, heaviness fix)

- **Date (UTC) / duration:** 2026-12-06T14:58:43Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 4272f384ca4385c7a4980f7370e1393752e793c6 / PR 662
- **Area / components under test:** gateway (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Owner PC local-ci checks test-all, desktop, volunteer-setup-ps1, scripts on PR 662 head 4272f384

## How it was run

scheduled task P2P-AI local checks (scripts/local_ci.py); test-all forced re-run after a 60 min timeout in the Node Rust build

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

4/4 checks pass: desktop 10 steps, scripts, volunteer-setup-ps1, test-all re-run (gateway Go ok, conformance 129/0, all language suites pass)

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

First test-all pass timed out in Node Rust cargo build (not touched by this PR); earlier head dbd77c85 failed desktop setup_bundle check (fixed) and one shared-replica test (PC load flake)

## Verdict: pass

No reason recorded.

## How to reproduce

python scripts\local_ci.py once --repo Shatoshinakamoto/P2P-AI --check test-all --sha 4272f384ca4385c7a4980f7370e1393752e793c6 --force

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pc-log-extract.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_145843Z_gateway_4272f38`
