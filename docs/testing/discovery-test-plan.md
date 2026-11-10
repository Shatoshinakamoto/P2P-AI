# Test plan: node auto discovery and gateway re-selection on real hosts

* **Status:** pending, to be run by the maintainer on their own machines (like stages 2 and 3 of [two-host-tls-test-plan.md](two-host-tls-test-plan.md)). Nobody else needs to wait on it.
* **Sources:** [features/node-discovery.md](../features/node-discovery.md), ADR-021, [features/decentralized-gateway.md](../features/decentralized-gateway.md).

## Goal
Show that a node with `"discovery": "auto"` finds two gateways through a public directory, picks the faster one that offers open enrollment, attaches at `public` trust without any token, serves a chat, and moves to the other gateway when it becomes clearly faster, using only the shipped programs.

## Why this cannot run on one machine
The node, the directory client and the probe client refuse private, loopback and link-local addresses and any http URL on purpose (SSRF, CWE-918, and the address is re-checked after DNS). Unit and integration tests switch that check off in code; a real run must not. So the hosts need public DNS names and certificates (Let's Encrypt, or a private CA that the node host trusts system-wide).

## Setup
| Role | Host | Runs |
|---|---|---|
| Directory | any public host | `decentralized/directory` (`npm start`, `DIRECTORY_LISTEN=127.0.0.1:8787`) behind a TLS reverse proxy at `https://dir.<domain>` |
| Gateway A | host 1, DNS `a.<domain>` | Go gateway: `GATEWAY_NODE_OPEN_ENROLLMENT=true`, `GATEWAY_NODE_OPEN_MAX=5`, `GATEWAY_DISCOVERY_ADVERTISE=on`, `GATEWAY_DISCOVERY_DIRECTORIES=https://dir.<domain>`, `GATEWAY_DISCOVERY_KEY_FILE`, `GATEWAY_DISCOVERY_PUBLIC_URL=https://a.<domain>`, `GATEWAY_DISCOVERY_ATTACH_URL`, `GATEWAY_DISCOVERY_ENROLLMENT=open`, `GATEWAY_DISCOVERY_TERMS_URL` |
| Gateway B | host 2, DNS `b.<domain>` | the same with its own key file and URLs (put it in another region or add delay with `tc qdisc add dev eth0 root netem delay 80ms`) |
| Node | a third machine, or host 3 | any of the five nodes with the config below |

Node config (no `gateway_url`, `gateway_id`, `gateway_public_key_hex` or `enroll_token_file`; the node refuses to start with them):
```json
{ "node_name": "disc-test", "discovery": "auto", "discovery_directories": ["https://dir.<domain>"], "ollama_url": "http://127.0.0.1:11434", "mode": "PUBLIC" }
```
Use `mode: PUBLIC`, because gateways send origin `public` and a `TRUSTED` node refuses it.

## Steps
1. Start the directory, then both gateways. `curl https://dir.<domain>/v1/adverts` lists two signed adverts.
2. On the node host: `p2pnode --config node.json --discover` lists both gateways with `median_ms` and `enrollment: open`. Record the numbers.
3. Start the node. Expect the log line `discovery auto: gateway <id> (<ms> ms)` naming the faster gateway, then attachment.
4. On that gateway: `GET /v1/admin/nodes/attached` shows the node (open peers count against `GATEWAY_NODE_OPEN_MAX`). A chat completion with a public-trust key is answered by the node; a key that needs `trusted` gets 503.
5. Re-selection: make the current gateway slower (netem delay of 100 ms or more) and wait up to 15 minutes. Expect `discovery auto: switching to gateway <other id>` (Go node: `switching`), the old session ends cleanly, and the node attaches to the other gateway. A change of less than 20 ms or 25 % must not switch (flapping check).
6. Stop the directory. The node keeps its gateway (a failed discovery never switches). Restart it and confirm nothing changed.
7. Stop the gateway the node uses. Expect the node to leave and pick the other one on the next check (or after restart for a supervisor-managed node).

## Pass criteria
| # | Check | Evidence |
|---|---|---|
| 1 | Both adverts verify and list `enrollment: open` | `--discover` output |
| 2 | The node picks the lower median and attaches without a token | node log, `/v1/admin/nodes/attached` |
| 3 | Trust is `public` | the attached-nodes record |
| 4 | Chat is served; a `trusted`-only key is refused | two requests |
| 5 | A clear latency change switches the gateway within about 15 minutes; a small one does not | node log with times |
| 6 | Directory outage never switches | node log |
| 7 | A node with `gateway_url` or `enroll_token_file` set plus `discovery: auto` refuses to start (exit 2) | exit code |

## Security of the test
Fresh keys and DNS names; delete them afterwards. Do not switch off certificate checks or the address check. The test uses no enrollment token on purpose: if the node ever sends one to a discovered gateway, stop and report it (CWE-522).

## Rollback
Stop the three programs, delete the key files and the DNS records, remove the netem rule (`tc qdisc del dev eth0 root`).
