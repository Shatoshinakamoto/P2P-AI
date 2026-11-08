# NodeBridge

> **Legacy adapter (2026-11-07).** The Go gateway now accepts NODE-SPEC nodes itself on its node port
> (`GATEWAY_NODE_LISTEN`, see `P2P-AI-Gateways/SPEC.md` and `docs/configuration/docker-compose.md`), and no
> Compose file in this repository starts NodeBridge any more. NodeBridge stays for the Python, TypeScript and
> Rust gateways, which do not have built-in node attachment yet. Whether to port node attachment to them or retire the
> bridge is decided in [ADR-017 in `docs/DECISIONS.md`](../../docs/DECISIONS.md#adr-017--nodebridge-lifecycle-retire-it-from-deployments). The key format is shared: an existing
> `BRIDGE_KEY_FILE` can be reused as the Go gateway's `GATEWAY_NODE_KEY_FILE`.

Translates between NODE-SPEC nodes (`P2P-AI-Nodes/spec/NODE-SPEC.md`: outbound-only `/v1/node/{hello,auth,capabilities,heartbeat,events,command_result}`, Ed25519-signed commands) and the gateway contract (`P2P-AI-Gateways/SPEC.md`: `/v1/nodes/register|heartbeat`, gateway calls `<endpoint>/api/chat` with HMAC).

## How it works
Node → bridge (NODE-SPEC). On capabilities/heartbeat the bridge registers the node with the gateway, advertising its loaded Ollama models and tier VRAM. Gateway → `POST /n/{peer}/api/chat` → bridge issues a signed `run_inference` command, collects token/tool_calls/completed/error events and replies as Ollama NDJSON/JSON.

## Run
```
pip install -r requirements.txt
set BRIDGE_LISTEN=127.0.0.1:8090 BRIDGE_GATEWAY_URL=http://127.0.0.1:8080 BRIDGE_ENROLL_TOKEN=<>=16 chars> BRIDGE_SIGNING_KEY=<same as GATEWAY_SIGNING_KEY>
python -m p2p_nodebridge
```
Startup prints `gateway_public_key_hex`; put it in each node's config. Env: `BRIDGE_LISTEN`, `GATEWAY_URL`, `ENROLL_TOKEN`, `GATEWAY_ID`, `KEY_FILE`, `ENDPOINT_BASE`, `SIGNING_KEY`, `ALLOWED_PEERS`, `MAX_NODES`, `JOB_TIMEOUT_S`, `MODEL_DIGESTS` (JSON map enabling `load_model`), all with the `BRIDGE_` prefix. Use node `heartbeat_interval_s` ≈ 0.5–1 for low latency.

## Security
HMAC + timestamp window + nonce cache on gateway calls; Ed25519 node auth and signed commands; secrets only via env. **No TLS** — front with a TLS reverse proxy. No per-IP hello rate limit; in-memory single process.

## Limitations
Models must already be loaded in the node's Ollama (or supply `BRIDGE_MODEL_DIGESTS`); only gpu/cpu kinds are emitted (no 4th-cluster `distributed` kind); unit tests in `tests/test_bridge.py` plus the cross-language run of `scripts/e2e-matrix.ps1` (20/20, 2026-11-02).
