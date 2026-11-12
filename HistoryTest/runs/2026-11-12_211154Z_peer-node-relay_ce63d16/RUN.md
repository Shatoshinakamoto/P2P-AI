# 2026-11-12_211154Z_peer-node-relay_ce63d16 — Peer node gateway relay: setup.sh, setup.ps1 address rules and the rendered Compose layout

- **Date (UTC) / duration:** 2026-11-12T21:11:54Z / 7.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** ce63d16db784fc2d92e7f8f475bb916d2e4da94d / claude/project-thread-zbymsc
- **Area / components under test:** peer-node-relay (unit test)
- **Machine:** cloud container

## What was tested and why

deploy/peer-node now sends the node's gateway connection through a gateway relay instead of putting the node on an ordinary outbound bridge. These unit tests run the real setup.sh (--no-start) and render the real Compose files with docker compose config: the Go node joins only backend and relay_internal, the relay alone is on gateway_egress and publishes no port, internal networks have no host address on their bridge, the relay target comes from the gateway URL (443 default), private addresses need --gateway-on-lan, loopback/localhost/link-local/port 0 are refused even with it, other node languages get compose.direct-gateway.yml with a warning, host-Ollama and extra OS pairs keep the relay dependency, a release archive's digest-pinned P2P_EGRESS_IMAGE reaches .env and an unpinned one is ignored, a start without a build stops before writing when the relay image is missing; and setup.ps1 (PowerShell 7.4 in the pinned Microsoft container, stub docker, no network) applies the same address rules.

## How it was run

python3 -I scripts/test_peer_node_relay.py -v; Docker 29.9.2 and Compose v5.6.1 for docker compose config (nothing started); PowerShell from mcr.microsoft.com/powershell:7.4-ubuntu-22.04 pinned by digest, run with --network none, --cap-drop ALL, read-only root and a read-only copy of deploy/peer-node.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 0 (tests); exit code 0; duration 7.2 s.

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
- `projects/input/test_peer_node_relay.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_211154Z_peer-node-relay_ce63d16`
