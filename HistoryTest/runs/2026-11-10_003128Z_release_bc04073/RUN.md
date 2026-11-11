# 2026-11-10_003128Z_release_bc04073 — PC batch pass 2: unit, Windows Go tests, docker-p2p, negative, restart, federation, Ubuntu sandbox

- **Date (UTC) / duration:** 2026-11-10T00:31:28Z / 1354.0 s
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** bc040737b3f689f810cf705617c156d83ca6ecf3 / not recorded
- **Area / components under test:** release (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Second batched integration pass on the Windows PC after about 20 merges: Python unit tests, Go gateway tests on Windows, TypeScript gateway build, decentralized packages, docker-p2p with Go and Python gateways, docker-negative, docker-restart, docker-federation (Go, Python), Ubuntu sandbox image build and smoke.

## How it was run

Windows PC, Docker Desktop, mock model backend for the docker suites. Code from a git bundle (hash in b2-hash.txt). p2p.py docker-* suites with their own compose projects.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T09:22:59Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Unit 22 tests OK. Go gateway tests on Windows ok. docker-p2p Go 31/31, Python 31/31. docker-negative, docker-restart, docker-federation Go and Python: pass (JSON reports). Ubuntu sandbox smoke 51/51. Decentralized gateway tests pass. TypeScript gateway build ok.

passed not counted, failed not counted, skipped not counted; duration 1354.0 s.

## Failures and analysis

Go node tests on Windows: build failed (b2-node-go.log, internal/node). This is a product fault on Windows (a Unix-only symbol in a non-tagged file); fixed later in PR #209.

## Verdict: partial

Everything passed except the Windows build of the Go node tests.

## How to reproduce

Check out commit `bc040737b3f6` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/b2/b2-clone.log`: log of the run
- `logs/b2/b2-dec-directory.log`: log of the run
- `logs/b2/b2-dec-gateway.log`: log of the run
- `logs/b2/b2-dec-protocol.log`: log of the run
- `logs/b2/b2-dec-web.log`: log of the run
- `logs/b2/b2-done.txt`: log of the run
- `logs/b2/b2-fed-go.json`: log of the run
- `logs/b2/b2-fed-go.log`: log of the run
- `logs/b2/b2-fed-python.json`: log of the run
- `logs/b2/b2-fed-python.log`: log of the run
- `logs/b2/b2-gw-go.log`: log of the run
- `logs/b2/b2-hash.txt`: log of the run
- `logs/b2/b2-neg-go.json`: log of the run
- `logs/b2/b2-neg-go.log`: log of the run
- `logs/b2/b2-node-go.log`: log of the run
- `logs/b2/b2-p2p-go.log`: log of the run
- `logs/b2/b2-p2p-python.log`: log of the run
- `logs/b2/b2-restart-go.json`: log of the run
- `logs/b2/b2-restart-go.log`: log of the run
- `logs/b2/b2-sha.txt`: log of the run
- `logs/b2/b2-toolkit.log`: log of the run
- `logs/b2/b2-ts-gw.log`: log of the run
- `logs/b2/b2-ubuntu-env.log`: log of the run
- `logs/b2/b2-ubuntu-rel.log`: log of the run
- `logs/b2/b2-ubuntu-smoke.log`: log of the run
- `logs/b2/b2-unit.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 7 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-10_003128Z_release_bc04073`
