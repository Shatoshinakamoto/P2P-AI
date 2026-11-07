# Peer node: `deploy/peer-node/compose.yml`

What a **compute supplier** runs: one P2P node and its own Ollama, attached to a gateway that runs on another machine. No gateway, web or database runs here.

## Overview

A peer node offers its machine's CPU or GPU to a P2P-AI network. It needs only two long-running containers:

* `ollama`: runs the models on this machine.
* `p2p-node`: connects out to the gateway, receives signed jobs, runs them on the local Ollama and streams the answers back.

The node always calls the gateway; the gateway never calls the node. So the node's machine needs **no open port and no port forwarding**, and the gateway never sees this machine's Ollama.

## How it works

```mermaid
sequenceDiagram
  participant N as p2p-node (this machine)
  participant G as Gateway (remote, https :8090)
  participant O as Ollama (this machine)
  N->>G: hello + enrollment token
  G-->>N: challenge
  N->>G: auth: signed with the node's own key
  N->>G: capabilities: hardware and models
  loop every heartbeat (5 s)
    N->>G: heartbeat
    G-->>N: signed jobs (Ed25519, 60 s lifetime, one-time nonce)
    N->>N: check signature against the gateway public key
    N->>O: /api/chat
    N->>G: events and result
  end
```

1. The gateway operator gives you three things: the gateway's **node address** (`https://<host>:8090`), the gateway's **public key** file (`gateway_public_key_hex`, not secret), and an **enrollment token** (secret).
2. On first start the node creates its own identity key in the `node_data` volume. Its peer id is derived from that key; the gateway shows the node as `<P2P_NODE_NAME>-<first 6 hex of the peer id>`.
3. A job is run only if its signature verifies against the gateway public key, it names this gateway's id, it has not expired and its nonce was not seen before.

## How it is secure

| Threat | Control | Reference |
|---|---|---|
| Someone attaches a fake node | The gateway requires the enrollment token on `hello`; optional `GATEWAY_NODE_ALLOWED_PEERS` on the gateway | NIST IA-3, CWE-306 |
| Someone sends the node fake jobs | Every job is Ed25519-signed by the gateway; the node checks signature, gateway id, expiry and nonce | CWE-345, CWE-294 |
| Token or prompts read on the network | The node refuses a non-`https://` gateway URL (`P2P_NODE_REQUIRE_HTTPS=1`); certificates are verified, optionally pinned | CWE-319, CWE-295 |
| Token leaked through the environment | The token is a Compose secret file, not an environment value | CWE-526 |
| Ollama reached from outside | Ollama has no host port and sits on an internal network only the node joins | NIST SC-7 |
| Model or tool downloaded by a job | The node never pulls models (`allow_pull` false) and serves only `P2P_NODE_MODELS`; jobs are typed inference only | NIST CM-7 |
| Container breakout impact | Non-root, all capabilities dropped, no privilege escalation, read-only root filesystem | CIS Docker 5.3, 5.12, 5.25 |

Following these controls does not make a deployment compliant with any standard by itself; that needs an assessment.

## How to use it

```bash
cd deploy/peer-node
cp .env.example .env            # edit NODE_LANG, P2P_NODE_NAME, P2P_GATEWAY_NODE_URL, P2P_GATEWAY_ID, P2P_NODE_MODELS
mkdir -p gateway secrets
cp /path/from/operator/gateway_public_key_hex gateway/
printf '%s\n' '<token from the gateway operator>' > secrets/enroll_token
chmod 600 secrets/enroll_token
docker compose --profile init run --rm model-init     # download the models once
docker compose up -d --build
docker compose logs -f p2p-node                       # "starting go node my-peer-node", then heartbeats
```

The gateway operator can read the public key over TLS from the gateway's node port: `GET https://<host>:8090/v1/node/identity` returns `gateway_id` and `gateway_public_key_hex`. Compare it with the file you were given before trusting it.

Stop with `docker compose down`. `docker compose down -v` also deletes the models and the node's identity key (the node then gets a new peer id, and an allow-list on the gateway must be updated).

## Files

| Path | Secret | What it is |
|---|---|---|
| `deploy/peer-node/.env` | no | Settings below. Ignored by git. |
| `deploy/peer-node/gateway/gateway_public_key_hex` | no | The gateway's public node key, 64 hex. Mounted read-only at `/gateway`. |
| `deploy/peer-node/gateway/ca.pem` | no | Optional CA bundle when the gateway certificate comes from a private CA. |
| `deploy/peer-node/secrets/enroll_token` | **yes** | The enrollment token, 16-512 printable characters. Keep it `chmod 600`. Ignored by git. |

## Configuration keys (`.env`)

| Key | Type | Default | Allowed values | Required | Description and security impact |
|---|---|---|---|---|---|
| `NODE_LANG` | string | `go` | `go`, `rust`, `cpp`, `typescript`, `python` | no | Node implementation (`deploy/Dockerfile.node.<lang>`). All five behave the same on the wire. The Rust node does not support `P2P_NODE_TLS_CA_FILE` or the pin yet and refuses to start with them. |
| `P2P_NODE_NAME` | string | none | `[A-Za-z0-9._-]{1,64}` | yes | Display name for the gateway operator. |
| `P2P_GATEWAY_NODE_URL` | URL | none | `https://host[:port]` | yes | The gateway's node port. `http://` is refused. |
| `P2P_GATEWAY_ID` | string | none | `[A-Za-z0-9._-]{1,64}` | yes | The gateway's `GATEWAY_ID`. Jobs for any other id are rejected. |
| `P2P_NODE_MODELS` | list | none | comma-separated Ollama tags | yes | Models this node serves and `model-init` downloads. |
| `P2P_NODE_TLS_CA_FILE` | path | empty | `/gateway/<file>` | no | CA bundle for a private-CA gateway certificate. Without it the system trust store is used. |
| `P2P_NODE_TLS_PIN_SHA256` | hex | empty | 64 lowercase hex | no | SHA-256 of the gateway's leaf certificate (DER). Checked in addition to the chain, never instead. Rotating the certificate needs a new pin. |
| `P2P_NODE_MAX_CPU_UTIL_PCT` | number | `95` | 1-100 | no | The node refuses new jobs above this host CPU use. |
| `P2P_NODE_HEARTBEAT_S` | integer | `5` | 1-300 | no | How often the node polls the gateway. Lower is faster to pick up jobs and more traffic. |
| `P2P_NODE_IMAGE` | image | `p2p-ai/node:<NODE_LANG>` | image reference | no | Use a published image instead of building; pin it by digest. |

Fixed in the Compose file (not settable): `P2P_NODE_REQUIRE_HTTPS=1`, `P2P_NODE_ENROLL_TOKEN_FILE=/run/secrets/enroll_token`, `P2P_NODE_GATEWAY_PUBKEY_FILE=/gateway/gateway_public_key_hex`, `P2P_NODE_OLLAMA_URL=http://ollama:11434`. The entrypoint and every value check are described in [commands/node-entrypoint.md](../commands/node-entrypoint.md).

## What the gateway operator must set

On the gateway (see [docker-compose.md](docker-compose.md) and [P2P-AI-Gateways/SPEC.md](../../P2P-AI-Gateways/SPEC.md)):

* `GATEWAY_NODE_LISTEN=0.0.0.0:8090`, `GATEWAY_NODE_KEY_FILE`, `GATEWAY_NODE_PUBKEY_FILE`, `GATEWAY_ENROLL_TOKEN`, `GATEWAY_ID`.
* `GATEWAY_TLS_CERT` and `GATEWAY_TLS_KEY` (they cover the node port), and no `GATEWAY_ALLOW_INSECURE_HTTP`. The gateway refuses a non-loopback node listener without TLS unless that insecure flag is set.
* Publish port 8090 to the network the nodes come from (firewall it to those networks where possible). The root dev Compose file does not publish it.
* Optional: `GATEWAY_NODE_ALLOWED_PEERS` with each node's peer id.

## Dependencies

| Component | Version | Purpose | CVE check |
|---|---|---|---|
| `ollama/ollama` | 0.40.13, pinned by digest | Model runtime | Scanned by trivy in CI when CI runs; not re-checked live on 2026-11-07 |
| Node images | built from this repository | See [build-matrix.md](../build-matrix.md) | Same |

## Limitations and known risks

* **CPU-only declaration.** The entrypoint tells the gateway the node has 2 CPU cores, 4 GB RAM and no GPU, whatever the machine has. Ollama can still use a GPU (uncomment the `deploy` block), but the gateway schedules the node as CPU-only. Declaring real hardware is a to-do.
* The gateway trusts what a node reports (hardware, models). Per-node approval or attestation is a to-do (`TODO(security)` in SECURITY-LOG, 2026-11-07).
* An attached node is held by one gateway replica. Several gateway replicas behind one address are not supported for nodes yet.
* Not yet run against a remote gateway over a real network; the same path is tested on one machine.

## Troubleshooting

* **`P2P_NODE_GATEWAY_URL must be https://`**: use the https address of the gateway's node port.
* **`P2P_NODE_ENROLL_TOKEN_FILE is unreadable`** or **`secret enroll_token: file not found`**: create `secrets/enroll_token`.
* **Gateway log `hello refused (bad enrollment token)`**: the token differs from the gateway's; ask the operator.
* **TLS errors in the node log**: wrong CA or pin, or the gateway certificate does not name the host in `P2P_GATEWAY_NODE_URL`. Never work around it by switching to `http://`.
* **`model not loaded on node`**: run `docker compose --profile init run --rm model-init`.
