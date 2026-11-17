# 2026-11-17_071343Z_federation_ea821d2 — Hub link through a CONNECT proxy: Go gateway, TypeScript gateway and runner tests (phase 3a)

- **Date (UTC) / duration:** 2026-11-17T07:13:43Z / 124.1 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** ea821d2f9d2df2de1c477632be7605128b3d42ed (plus uncommitted changes) / not recorded
- **Area / components under test:** federation (unit test)
- **Machine:** cloud container

## What was tested and why

The unit tests behind GATEWAY_FEDERATION_PROXY (TestFederationProxy plus the config cases), DGW_FEDERATION_PROXY and DGW_HUB_PROXY (connect_proxy.test.ts), and the runner's docker-federation --via-reach steps (DockerFederationTests), with each package's full suite.

## How it was run

Run in the cloud container: go test ./... in P2P-AI-Gateways/Go; npm test in decentralized/gateway; python3 -I scripts/test_p2p_runner.py.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 44, failed 0, skipped 0 (tests); exit code 0; duration 124.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

see command.txt

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_071343Z_federation_ea821d2`
