# 2026-11-21_182017Z_stuns_e365c82 — P2P-AI-Stuns packaging (ADR-032 phase 4): p2preach stuns, image, Compose, master registry interop

- **Date (UTC) / duration:** 2026-11-21T18:20:17Z / not recorded
- **Requested by / task or thread:** Plan master gateway and STUN opt-out
- **Commit / branch / PR:** e365c8299f962b3d38f377ce0554ab9d101c9820 / claude/project-thread-o1gemy
- **Area / components under test:** stuns (integration test)
- **Machine:** cloud container

## What was tested and why

The new p2preach stuns / stuns-register commands (P2P-AI-Stuns server that signs and posts its registration to the master registry), the deploy/Dockerfile.stuns image, the deploy/stuns Compose folder and the release.py entries; and that the Go-signed registration is accepted by the real master registry in P2P-AI-Private.

## How it was run

Cloud container (root, so P2P_REACH_TEST_ALLOW_ROOT=1 for test binaries). 1) go test -v of the new p2preach tests and go test ./... of P2P-AI-Nodes/Go. 2) Cross builds of p2preach for windows/amd64, darwin/arm64, linux/arm64. 3) python3 -m unittest scripts/test_release.py. 4) scripts/check-dockerfile-pins.py and compose-hardening-check.py -f deploy/stuns/compose.yml --allow-public-ports. 5) docker build of deploy/Dockerfile.stuns, the container started dormant (no registry), natcheck against it on 127.0.0.1:3478. 6) P2P-AI-Private (branch claude/project-thread-o1gemy on main 29f8e29, uncommitted changes: Stuns service built from this repo's Dockerfile.stuns, native run uses p2preach stuns): master/local/master_local.py --p2p-ai ../P2P-AI (native) and, after master-init --local-test and compose up --build with profile stuns, master_local.py --compose; docker inspect of the Stuns container.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

p2preach tests 9/9 named tests PASS and every Go package ok; 3 cross builds ok; release tests 45 OK; Dockerfile.stuns PASS in the pin check (the 10 violations listed are pre-existing in other and archived Dockerfiles); Compose hardening 14 passed 0 failed; dormant container logged it is not registering and answered STUN; Private native master run 18 passed 0 failed (p2preach stuns registered itself, was probed and listed in the root-verified list); Private Compose run 17 passed 0 failed with the new image (first try 'registry not reachable' while the registry started, then 'listed'); container user 10008, read-only root, cap_drop ALL, no-new-privileges, only 3478/udp (loopback in the local overlay).

passed 54, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

cd P2P-AI-Nodes/Go && go test ./... ; docker build -f deploy/Dockerfile.stuns -t p2p-ai/stuns:dev . ; in P2P-AI-Private: python3 master/local/master_local.py --p2p-ai ../P2P-AI and the --compose mode (docs/local-test-run.md)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/compose-hardening.log`: log of the run
- `logs/cross-builds.log`: log of the run
- `logs/dockerfile-pins.log`: log of the run
- `logs/dormant-container.log`: log of the run
- `logs/go-nodes-all.log`: log of the run
- `logs/p2preach-stuns-tests.log`: log of the run
- `logs/private-master-compose.log`: log of the run
- `logs/private-master-native.log`: log of the run
- `logs/private-stuns-container-inspect.txt`: log of the run
- `logs/release-tests.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_182017Z_stuns_e365c82`
