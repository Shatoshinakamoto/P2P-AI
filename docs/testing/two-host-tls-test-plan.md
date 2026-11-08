# Test plan: peer node and gateway on two machines over TLS

* **Status:** stage 1 passed (2026-11-08); stages 2 and 3 pending, run manually by the maintainer on their own machines (decided 2026-11-08). Nobody else needs to wait on them.
* **Sources:** NEXT_TODO 0.4 / P0.4, `docs/production-readiness.md` (Transport), `docs/MASTER-TODO.md` section 1 ("Two-host test").

## Goal

Show that a compute supplier's node on one machine attaches to a gateway on another machine over TLS with a real certificate, gets approved, and serves chat, using only the shipped files: `deploy/gateway/compose.yml` ([gateway-compose.md](../configuration/gateway-compose.md)) on the gateway host and `deploy/peer-node/setup.sh` or `setup.ps1` ([peer-node-setup.md](../commands/peer-node-setup.md)) on the node host.

## Stages

| Stage | Setup | Certificate | How | Status |
|---|---|---|---|---|
| 1 | One Linux host, two Compose projects; the node reaches the gateway only through its published port on the Docker bridge address | Test CA plus pin | `scripts/peer-node-tls-test.sh` ([peer-node-tls-test.md](../commands/peer-node-tls-test.md)) | **Passed 2026-11-08**: 13 checks plus smoke 16/16 |
| 2 | Two machines on one LAN (for example the maintainer's Windows PC as the node, a Linux machine or VM as the gateway) | Private CA, distributed with `--ca-file` | Steps below | To run |
| 3 | Two machines on different networks (gateway on a public address or VPS, node behind home NAT) | Public CA (for example Let's Encrypt) for the gateway's DNS name | Steps below, without `--ca-file` | To run |

## Preconditions

* Gateway host: Linux with Docker Engine and Compose v2, SELinux or AppArmor left enforcing, a firewall that allows inbound TCP 8090 from the node's network only. Stage 3: a DNS name pointing at it and a certificate for that name.
* Node host: Docker (Docker Desktop on Windows), outbound https allowed, no inbound port needed. 8 GB RAM is enough for `llama3.2:1b`.
* Secrets generated fresh for the test and destroyed after it.

## Steps

### Gateway host

1. `cd deploy/gateway && cp .env.example .env && chmod 600 .env`; fill in `GATEWAY_ID=two-host-test` and three fresh secrets.
2. Put the certificate and key in `tls/` (stage 2: issue them from a test CA with the SAN set to the gateway's LAN name or IP; stage 3: the public certificate). `sudo chown 10001:10001 tls/gateway.key && chmod 600 tls/gateway.key`.
3. `docker compose up -d --build --wait`, then `docker compose exec gateway cat /pub/gateway_public_key_hex`.
4. Send the node owner the node address, the gateway id and the public key by one channel (for example chat), and the enrollment token by another (for example a password manager share).

### Node host

5. Linux or macOS: `deploy/peer-node/setup.sh --gateway-url https://<gateway>:8090 --gateway-id two-host-test --pubkey <key> --token-file <file> [--ca-file ca.pem] --name two-host-node`. Windows: the same with `setup.ps1`.
6. Expect exit 0 and `p2p-node is running`.

### Gateway host again

7. `GET /v1/admin/nodes/attached`: the node appears as `two-host-node-<6 hex>`, `approved: false`. A chat request returns 503.
8. Approve it with limits, then send a chat completion: the answer comes from the node's Ollama.
9. Revoke the approval: the next chat returns 503.

## Pass criteria

| # | Check | Evidence to record |
|---|---|---|
| 1 | The node port answers only over TLS 1.2 or 1.3 with the expected certificate | `openssl s_client -connect <gw>:8090 -servername <name>` output (protocol, chain); `-tls1_1` refused |
| 2 | Plain http to 8090 does not serve the API | `curl http://<gw>:8090/v1/node/identity` |
| 3 | `setup` refuses `http://`, a wrong key and a wrong pin against the real gateway | exit codes 2, 4, 4 |
| 4 | The node attaches, waits for approval, serves after approval, stops after revoke | steps 7 to 9, gateway log lines |
| 5 | Wrong token refused | gateway log `hello refused (bad enrollment token)` |
| 6 | No inbound port open on the node host | `docker compose ps` shows no published ports; `ss -ltn` / `netstat -an` unchanged |
| 7 | Traffic is encrypted | a packet capture on the node host shows only TLS records to 8090 (no prompt text) |
| 8 | Gateway restart: the node re-attaches by itself and is still approved | `docker compose restart gateway`, then step 8 again |
| 9 | Node host restart (Docker restart): the node keeps its peer id | same peer id before and after |
| 10 | Latency | first-token time and tokens per second for one prompt, recorded as the latency baseline |

Record each run in `STATUS.md` (date, machines, OS and Docker versions, stage, commit, results) and tick the item in `docs/MASTER-TODO.md`.

## Security of the test

* Fresh secrets and a test CA per run; delete them afterwards. Never reuse production tokens.
* Do not open 8080 (the API) to the network for the test; use it from the gateway host.
* Never switch off certificate verification or SELinux to get past a failure; record the failure instead.

## Rollback

`docker compose down -v` on both hosts removes containers, volumes, keys and models. Remove the firewall rule for 8090.
