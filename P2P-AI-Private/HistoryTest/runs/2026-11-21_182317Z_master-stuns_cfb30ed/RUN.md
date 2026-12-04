# 2026-11-21_182317Z_master-stuns_cfb30ed — Master with the public P2P-AI-Stuns image (p2preach stuns, ADR-032 phase 4)

- **Date (UTC) / duration:** 2026-11-21T18:23:17Z / not recorded
- **Requested by / task or thread:** Plan master gateway and STUN opt-out
- **Commit / branch / PR:** cfb30edb631b9d359a3b0c245f1d6f1e1d93ccd9 / claude/project-thread-o1gemy
- **Area / components under test:** master-stuns (integration test)
- **Machine:** cloud container

## What was tested and why

That the master layout works with the public P2P-AI-Stuns server: the native local run starts p2preach stuns (Go-signed sign-up) and the Compose stuns service is built from P2P-AI deploy/Dockerfile.stuns.

## How it was run

Cloud container. P2P-AI at e365c829 (phase 4 commit). Native: python3 master/local/master_local.py --p2p-ai ../P2P-AI --keep. Compose: docker compose -f deploy/compose.yml -f deploy/compose.local.yml --profile stuns down -v, up -d --build (deploy/.env and secrets from master-init.sh --local-test; dockerd with a registry mirror and the build_ca secret for the cloud's TLS proxy), then master_local.py --compose --p2p-ai ../P2P-AI and docker inspect of the stuns container.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Native 18 passed, 0 failed (p2preach stuns registered itself, passed the probe and is listed in the root-verified list). Compose 17 passed, 0 failed with the new image (the first sign-up came before the registry was up, the retry was listed). Stuns container: user 10008:10008, read-only root, cap_drop ALL, no-new-privileges, only 3478/udp (loopback in the local overlay).

passed 36, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

docs/local-test-run.md (native and --compose)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/private-master-compose.log`: log of the run
- `logs/private-master-native.log`: log of the run
- `logs/private-stuns-container-inspect.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_182317Z_master-stuns_cfb30ed`
