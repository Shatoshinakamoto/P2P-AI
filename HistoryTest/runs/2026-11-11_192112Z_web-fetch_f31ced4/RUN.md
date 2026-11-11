# 2026-11-11_192112Z_web-fetch_f31ced4 — Web fetch (node side) compose checks in docs and open mode, node Go tests, fs-workspace tests

- **Date (UTC) / duration:** 2026-11-11T19:21:12Z / 68.0 s
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** f31ced469ae2b825ac04a9f44c440202ca7c4d5d / not recorded
- **Area / components under test:** web-fetch (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Run the p2pweb web runner checks behind the egress proxy in docker compose in both proxy modes, the Go node tests on Windows, and the fs-workspace node tests.

## How it was run

Windows PC, Docker Desktop, compose project p2p-egress with profile web, open mode with P2P_WEB_PROBE_PRIVATE_URL=https://192.168.1.1.nip.io/, no TLS override.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T19:39:31Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

docs mode 26 checks 0 failed rc=0; open mode 26 checks 0 failed rc=0; node Go vet and test ok (egress, node, webrunner); fs-workspace node test 53/53.

passed 54, failed 0, skipped not counted; duration 68.0 s.

## Failures and analysis

None.

## Verdict: pass

All checks passed.

## How to reproduce

Check out commit `f31ced469ae2` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/hist4/tkweb-docs.log`: log of the run
- `logs/hist4/tkweb-done.txt`: log of the run
- `logs/hist4/tkweb-env.log`: log of the run
- `logs/hist4/tkweb-fsws-node.log`: log of the run
- `logs/hist4/tkweb-node-go.log`: log of the run
- `logs/hist4/tkweb-open.log`: log of the run
- `logs/hist4/tkweb-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_192112Z_web-fetch_f31ced4`
