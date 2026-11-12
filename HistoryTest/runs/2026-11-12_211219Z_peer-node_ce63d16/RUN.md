# 2026-11-12_211219Z_peer-node_ce63d16 — Peer node over TLS through its new gateway relay, with the sandbox and web runners

- **Date (UTC) / duration:** 2026-11-12T21:12:19Z / 55.4 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** ce63d16db784fc2d92e7f8f475bb916d2e4da94d / claude/project-thread-zbymsc
- **Area / components under test:** peer-node (e2e test)
- **Machine:** cloud container

## What was tested and why

The separate peer node (deploy/peer-node) used to put its node container on an ordinary outbound bridge that could reach the volunteer's LAN. Now the node joins only internal networks and reaches its gateway through the gateway relay. This run sets up a peer node with setup.sh --sandbox base --web docs --gateway-on-lan against a TLS gateway on the same Docker host (two Compose projects) and checks: a private gateway address is refused without --gateway-on-lan; the relay runs, is alone on gateway_egress and publishes no port; the Go node is on backend and relay_internal only; both internal networks have no host address on their bridge; from relay_internal the relay opens a tunnel to the gateway's node port only (the gateway API port, port 22, 1.1.1.1, cloud metadata and example.org are refused) and there is no direct connection to any of them; then the usual smoke over https (attach, approval, chat, sandbox run) and smoke_web (a page through the volunteer's web proxy) still pass with the node behind the relay.

## How it was run

P2P_TLS_TEST_WEB_CA=<the cloud container's TLS authority> bash scripts/peer-node-tls-test.sh --no-build --sandbox --web (TEST ONLY: that authority is added to the web runner's trusted set; verification stays on). Images built in this container from commit ce63d16 (git archive, gateway Go modules vendored on the host because the cloud's TLS proxy is not trusted inside docker build): p2p-ai/gateway:go, p2p-ai/node:go, p2p-ai/egress:dev, p2p-ai/web-runner:dev, p2p-ai/sandbox:dev from the repository Dockerfiles unchanged. p2p-ai/node:dev (mock Ollama and the smoke scripts) is a TEST ONLY stand-in (projects/input/Dockerfile.node-dev-standin): the hash-pinned pip layer of the image built at 12:29Z from deploy/requirements/node.txt (unchanged since 2026-11-03) with the commit's own files copied over it, the same COPY lines as deploy/Dockerfile.node, because pip cannot run inside docker build behind the cloud proxy. Docker 29.9.2, Compose v5.6.1.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 55.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ce63d16db784` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/Dockerfile.node-dev-standin`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_211219Z_peer-node_ce63d16`
