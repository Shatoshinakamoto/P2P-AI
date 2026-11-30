# 2026-11-30_111853Z_winbox-codex_de98a60 — Docker Desktop bridge to the host Codex runner (compose.windows-host.yml path) 6/6

- **Date (UTC) / duration:** 2026-11-30T11:18:53Z / not recorded
- **Requested by / task or thread:** codex windows sandbox thread
- **Commit / branch / PR:** de98a60d / 638
- **Area / components under test:** winbox-codex (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

The container path Pheonix chose: a codex-elevated runner listening on 127.0.0.1 only, the p2pegress socket bridge configured as in deploy/volunteer/compose.windows-host.yml, and a node-like client container with no network reading the runner's info through the socket.

## How it was run

PC, Windows 11 + Docker Desktop, normal user, wb7-bridge.ps1: build p2psandbox and the egress image (deploy/Dockerfile.egress), start the runner (codex-elevated, 127.0.0.1:7411), tmpfs volume uid 10008 gid 10001 mode 0750, bridge container user 10008:10001, cap_drop ALL, no-new-privileges, read-only, target host.docker.internal:7411; client curlimages/curl:8.11.1 with --network none, user 10001:10001, socket mount read-only; negative client user 10002:10002. Everything removed afterwards.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

6/6: egress image builds; runner up (host-os/codex-elevated); runner listens on loopback only; bridge accepted host.docker.internal as target and runs; no-network client in the node group got the runner's info record through the socket; a client outside the node group was refused. An earlier attempt in this session counted the info check as failed only because docker pull text was mixed into the output (the record itself came through); the script now pulls first and parses only the JSON.

passed 6, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

powershell -NoProfile -ExecutionPolicy Bypass -File wb7-bridge.ps1 (TEST ONLY, needs Docker Desktop and --setup done)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/bridge.log`: log of the run
- `logs/runner.err`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/wb7-bridge.ps1`: test project as it was given to the test
- `results/results.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_111853Z_winbox-codex_de98a60`
