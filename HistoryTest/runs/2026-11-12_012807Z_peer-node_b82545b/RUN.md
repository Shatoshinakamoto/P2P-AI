# 2026-11-12_012807Z_peer-node_b82545b — Volunteer peer node over TLS with the web runner in proxy mode open: a public page arrives, this host's own address by n

- **Date (UTC) / duration:** 2026-11-12T01:28:07Z / 134.0 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** b82545b4cc1b6837d32f4f3210fd23fc53225cf4 / claude/project-thread-zbymsc
- **Area / components under test:** peer-node (e2e test)
- **Machine:** cloud container

## What was tested and why

Mode open lets the volunteer's proxy reach every public host, so the LAN rule rests on the proxy alone: a public DNS name that resolves to this host's Docker bridge address must come back refused (private_address) and nothing may be sent. Also the layout checks and the page checks of the docs run.

## How it was run

scripts/peer-node-tls-test.sh --no-build --web with P2P_TLS_TEST_WEB_MODE=open and P2P_TLS_TEST_WEB_CA set to the cloud container's TLS authority (TEST ONLY: added to the web runner's trusted set; verification stays on). The same two-machine layout as the run before (deploy/gateway/compose.yml over TLS, approval on, GATEWAY_NET_TOOLS=admin; the peer node by setup.sh --web open, mock Ollama). SMOKE_WEB_PRIVATE_URL defaults to https://<Docker bridge address>.nip.io/, a public name for this host's own bridge address where the gateway's ports are published. Images as in the run before (main 8dc7f3c8 sources, unchanged by this branch; gateway:go and node:dev built with a TEST ONLY BuildKit secret for downloads). Docker 29, Compose v5.6.1.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 134.0 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_012807Z_peer-node_b82545b`
