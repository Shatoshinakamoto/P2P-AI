# 2026-11-15_073640Z_volunteer_3069a4a — Gateway-only stack on the PC with a node-only stack joining over the LAN, approval required

- **Date (UTC) / duration:** 2026-11-15T07:36:40Z / 290.0 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** 3069a4af / PR #493
- **Area / components under test:** volunteer (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Restructure step 2 on a real machine: setup.sh --role gateway (no node, no Ollama) publishes the node port with approval on; a second copy with --role node joins it over the PC's LAN address with the CA, pin, public key and enrollment token; the node must not be routed until the admin approves it, then a chat must work through the gateway.

## How it was run

PC: Windows, Docker Desktop 29.9.2, host Ollama 0.40.16. Two extracts of 3069a4af: rs1gw ran bash setup.sh --role gateway --public-host <lan-ip>; rs1nd ran COMPOSE_PROJECT_NAME=p2p-volnode bash setup.sh --role node --gateway-url https://<lan-ip>:8090 --gateway-on-lan --pubkey-file, --ca-file, --pin (computed with openssl from the gateway leaf) and --token-file from the gateway folder, --models llama3.2:1b (scripts/rs1-b.sh). Approval with scripts/rs1_approve.py over the admin API, then volunteer_stack_check.py on the gateway folder (scripts/rs1-b2.sh). Teardown scripts/rs1-c.sh.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Gateway setup exit 0 in 17 s: profiles gateway only, P2P_NODE_SCALE=0, P2P_NODE_OLLAMA_URL empty, node port 0.0.0.0:8090 with approval on, API on 127.0.0.1:8080 only; backend and gateway probes isolated; join info printed without the token. Node setup exit 0: host Ollama found, profiles host-ollama,linux, backend and relay probes isolated. Before approval the node was attached but not routed (approved False, routed False) and the stack check's attach check failed as expected. After POST /v1/admin/nodes/approve (200) the node was approved and routed; stack check 4 of 4, chat in 2438 ms. Both stacks taken down.

passed 4, failed 0, skipped not counted; duration 290.0 s.

## Failures and analysis

1. Git Bash curl on Windows uses Schannel, which refuses the stack's local CA with 'the revocation status is unknown' (curl exit 60), so the first approval attempt in rs1-b.sh got no answer; the approval was redone with Python's ssl module against the same CA (rs1-b2.sh). The printed 'Make an API key: curl --cacert ...' hint therefore fails in Git Bash on Windows; docs now say to add --ssl-no-revoke there (revocation cannot be checked for a local CA with no CRL; the chain and host name are still verified). 2. Teardown ran docker compose down -v, not the intended plain down (an edited script did not reach the PC), so the p2p-volunteer and p2p-volnode project volumes (gateway data, node data, sockets) were removed. They held only test state for this project name; bench-ollama-models and all other volumes were untouched. 3. The gateway role still builds the p2p-node image (scale 0 services are built by compose up --build); harmless, a later optimisation.

## Verdict: pass

No reason recorded.

## How to reproduce

See scripts/rs1-b.sh and rs1-b2.sh in artifacts; run from two extracts of the same commit on one machine with Docker Desktop and a host Ollama.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/rs1-b.sh`: other evidence
- `artifacts/rs1-b2.sh`: other evidence
- `artifacts/rs1-c.sh`: other evidence
- `artifacts/rs1_approve.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rs1-b.log`: log of the run
- `logs/rs1-b2.log`: log of the run
- `logs/rs1-c.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_073640Z_volunteer_3069a4a`
