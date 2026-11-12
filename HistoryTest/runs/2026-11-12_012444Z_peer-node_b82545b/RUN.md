# 2026-11-12_012444Z_peer-node_b82545b — Volunteer peer node over TLS with the sandbox runner and the web runner (proxy mode docs): setup, layout, smoke, web_fet

- **Date (UTC) / duration:** 2026-11-12T01:24:44Z / 184.0 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** b82545b4cc1b6837d32f4f3210fd23fc53225cf4 / claude/project-thread-zbymsc
- **Area / components under test:** peer-node (e2e test)
- **Machine:** cloud container

## What was tested and why

The volunteer path of web_fetch: setup.sh --web writes one COMPOSE_PROFILES line for sandbox and web, both runners start, the web runner is only on the internal network, the proxy publishes no port, the node joins neither web network; then smoke.py and smoke_web.py over https: a documentation page arrives through the volunteer's proxy as untrusted text, private and local addresses are refused by the gateway, an unlisted host is refused by the proxy in mode docs.

## How it was run

scripts/peer-node-tls-test.sh --no-build --sandbox --web with P2P_TLS_TEST_WEB_CA set to the cloud container's TLS authority (TEST ONLY: added to the web runner's trusted set; verification stays on). One Linux Docker host plays two machines: deploy/gateway/compose.yml with TLS on both ports, approval on, GATEWAY_EXEC=all, GATEWAY_NET_TOOLS=admin, workspace sync and tools on; the peer node set up by deploy/peer-node/setup.sh --sandbox base --web docs (mock Ollama via compose.tls-test.yml), attached over verified https with a pin. Images built in this container from the sources of main 8dc7f3c8, which this branch does not change (it changes compose files and scripts only): p2p-ai/gateway:go and p2p-ai/node:dev with a TEST ONLY BuildKit secret carrying the same authority for the module and package downloads (in no image layer); p2p-ai/node:go, p2p-ai/sandbox:dev, p2p-ai/web-runner:dev and p2p-ai/egress:dev from the repository Dockerfiles unchanged. Docker 29, Compose v5.6.1.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 184.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `b82545b4cc1b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_012444Z_peer-node_b82545b`
