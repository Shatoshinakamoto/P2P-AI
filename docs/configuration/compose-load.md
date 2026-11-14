# `deploy/compose.load.yml` (load test overlay)

## What it is
A test-only Compose overlay for the load and soak test, [commands/load-test.md](../commands/load-test.md). It goes on
top of `deploy/compose.yml` and `deploy/compose.multi.yml` (two nodes, each with its own mock Ollama). It is not a
deployment file.

* **Location:** `deploy/compose.load.yml`.
* **Format:** Compose Specification YAML; uses the `!override` merge tag (Docker Compose v2.24 or newer).
* **Load order:** last: `-f deploy/compose.yml -f deploy/compose.multi.yml -f deploy/compose.load.yml`.
* **Reload:** `docker compose ... up -d gateway` recreates the gateway with changed values. `scripts/load-soak.sh`
  builds a fresh project (`p2p-load`) for every run.
* **Secrets:** none in this file. The admin key, enrollment token, signing key and metrics token come from the env
  file `load-soak.sh` writes for each run.

## Keys

| Service and key | Value (default) | Required | What it does and its security effect |
|---|---|---|---|
| `gateway.ports` | `!override ["127.0.0.1:${LOAD_API_PORT:-18080}:8080"]` | yes | Publishes the test gateway on loopback only, on a port that does not collide with a dev stack on 8080 (CIS Docker 5.13). |
| `gateway.environment.GATEWAY_KEY_RATE_RPS` / `_BURST` | `${LOAD_KEY_RATE_RPS:-5}` / `${LOAD_KEY_RATE_BURST:-10}` | no | Per-key rate limit. The fallbacks are the gateway's own defaults. |
| `gateway.environment.GATEWAY_IP_RATE_RPS` / `_BURST` | `${LOAD_IP_RATE_RPS:-20}` / `${LOAD_IP_RATE_BURST:-40}` | no | Per-client-IP rate limit (all test clients share one IP). |
| `gateway.environment.GATEWAY_MAX_CONCURRENT_PER_KEY` | `${LOAD_MAX_CONCURRENT_PER_KEY:-4}` | no | In-flight requests per key. |
| `gateway.environment.GATEWAY_MAX_CONCURRENT_GLOBAL` | `${LOAD_MAX_CONCURRENT_GLOBAL:-256}` | no | In-flight requests for the gateway. |
| `gateway.environment.GATEWAY_STATE_FILE` | `/data/gateway-state.json` | yes | API key digests and usage on the gateway's volume, so a restart (`--chaos gateway`) keeps the keys, as `deploy/gateway/compose.yml` does. Written owner-only; holds digests, never keys (CWE-256). Added 2026-11-14. |
| `gateway.environment.GATEWAY_METRICS_TOKEN` | `${GATEWAY_METRICS_TOKEN:-}` | no | Turns on `/metrics` for the run (the scheduler counters). Secret; from the env file. |

**Security impact.** With the `LOAD_*` values unset, the gateway keeps its default limits (`load-soak.sh --mode
shedding`). `--mode capacity` sets them to 10,000 requests a second and 512 in flight per key: **SECURITY-WARNING,
TEST ONLY**, it removes flood protection (NIST SC-5). Never copy those values to a reachable gateway. Every other
setting, including `cap_drop: [ALL]`, `no-new-privileges`, the read-only root and the resource limits, comes unchanged
from `deploy/compose.yml`.

## Example

```
# deploy/compose.load.yml is used as it is; the per-run env file (written by load-soak.sh, mode 0600) holds:
GATEWAY_ADMIN_KEY=<random>
GATEWAY_ENROLL_TOKEN=<random>
GATEWAY_SIGNING_KEY=<random>
GATEWAY_METRICS_TOKEN=<random>
NODE_LANG=python
# capacity mode only (TEST ONLY):
LOAD_KEY_RATE_RPS=10000
LOAD_MAX_CONCURRENT_PER_KEY=512
```
