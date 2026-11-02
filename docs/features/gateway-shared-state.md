# Gateway shared state (Redis)

## 1. Overview
The Go gateway kept its rate limits in process memory and its API keys and monthly usage in a local JSON file (`GATEWAY_STATE_FILE`). That is correct for **one** gateway. With several replicas behind a load balancer, though, each replica had its own buckets, counters and key list. A client could multiply its rate limit by the replica count, exceed its monthly cap, and a key created or revoked on one replica was unknown on the others.

Setting `GATEWAY_REDIS_URL` moves all three into Redis, so every replica enforces the same limits, quotas and keys. Without it, behaviour is unchanged.

## 2. How it works
```mermaid
flowchart LR
  c[Client] --> lb[Load balancer]
  lb --> a[Gateway A]
  lb --> b[Gateway B]
  a & b -->|EVALSHA token bucket| r[(Redis)]
  a & b -->|HINCRBY usage:month| r
  a & b -->|HGET keydigest -> keys| r
```
| State | Redis layout | Notes |
|---|---|---|
| Rate limits (per IP, per key) | `<prefix>:rl:<scope>:<sha256(id)>` hash `{tk, ts}`, expiring | Atomic Lua token bucket on the **Redis server clock**, so replicas never disagree on time |
| Monthly usage | `<prefix>:usage:<YYYY-MM>:<sha256(id)>` hash `{p, c, r}`, 400-day TTL | `HINCRBY` in a transaction |
| API keys | `<prefix>:keys` (id to JSON record) and `<prefix>:keydigest` (SHA-256 digest to id) | Only digests are stored, never secrets. `admin-root` stays local (from `GATEWAY_ADMIN_KEY`) |

When Redis is attached at start-up, any keys from `GATEWAY_STATE_FILE` that Redis does not already have are imported (`HSETNX`, so Redis wins).

## 3. How it is secure
| Concern | Control | Reference |
|---|---|---|
| Limit bypass by spreading requests over replicas | One shared bucket per key or IP, evaluated atomically | CWE-770, NIST SC-5 |
| Quota bypass | Shared counters. Quota checks **fail closed** (HTTP 503 `usage_unavailable`) when Redis cannot answer | CWE-636, ASVS V1.14 |
| Revoked key still working on another replica | Every non-root key lookup reads Redis. A lookup error denies (401) | CWE-613, NIST AC-3 |
| Redis outage turning limits off | Rate limits fall back to the replica's **local** limiter (still enforced, per replica). They are never unlimited | NIST SC-5 |
| Silent half-configured cluster | An unreachable Redis at start-up stops the gateway (exit 1). Key creation fails if Redis cannot store the key | fail closed |
| Key-name injection or unbounded names | Request-derived IDs (client IP, key ID) are SHA-256 hashed before use in key names | CWE-74, CWE-400 |
| Plaintext credentials on the wire | `rediss://` (TLS >= 1.2, verification on) required for non-loopback Redis unless `GATEWAY_ALLOW_INSECURE_HTTP=true` (development only) | CWE-319, NIST SC-8 |
| Password leaks | URL never echoed in errors or logs. Treat `GATEWAY_REDIS_URL` as a secret | CWE-532, CWE-798 |
| Key secret exposure | Redis stores SHA-256 digests only | CWE-256 |
| Stalls | 500 ms per-operation timeout, 2 s dial timeout | CWE-400 |

Redis itself must be protected: require auth (`requirepass` or ACL users), enable TLS, keep it on a private network, and turn on persistence (AOF) so quotas survive a restart.

## 4. How to use it
```bash
# Production: TLS + ACL user; the URL is a secret (env var or secrets manager)
export GATEWAY_REDIS_URL='rediss://gateway:<password>@redis.internal:6380/0'
export GATEWAY_REDIS_PREFIX=p2pgw          # optional, per deployment
P2P-AI-Gateways/Go/gateway                 # start N replicas with the same settings

# Development with the root compose file
GATEWAY_REDIS_URL=redis://redis:6379/0 docker compose --profile cache up -d
```

## 5. Dependencies
| Name | Version | Purpose | CVE status |
|---|---|---|---|
| github.com/redis/go-redis/v9 | v9.23.0 (2026-10-05) | Official Redis client | No live lookup was possible from the build sandbox (vuln.go.dev blocked), 2026-11-02. CI `security-scans` runs govulncheck on every push. |
| github.com/alicebob/miniredis/v2 | v2.40.0 (2026-10-10) | In-process Redis for tests only (not linked into the binary) | Same as above |
| Go toolchain | go.mod now `go 1.26.0`, required by go-redis v9.23 | CI and `deploy/Dockerfile.gateway` use Go 1.27 | n/a |

## 6. Limitations and known risks
* The node registry and in-flight job state are still per replica. Nodes register with one gateway, so use sticky routing for node traffic, or run one "node-facing" replica.
* During a Redis outage, user keys stop working (fail closed) and rate limits are per replica. `admin-root` keeps working for recovery.
* Usage recorded during an outage goes to the local replica only and is not merged back.
* Redis Cluster and Sentinel URLs are not supported yet (single endpoint).

## 7. Troubleshooting
| Symptom | Cause and fix |
|---|---|
| `startup error: shared state (GATEWAY_REDIS_URL): cannot reach Redis` | Wrong host or port, auth failure, or TLS mismatch. Check `redis-cli -u "$GATEWAY_REDIS_URL" ping`. |
| `GATEWAY_REDIS_URL must use rediss://` | Use TLS, or for local development set `GATEWAY_ALLOW_INSECURE_HTTP=true`. |
| Every user key returns 401, admin works | Redis is down or unreachable. Look for `shared key lookup failed` in the logs. |
| `503 usage_unavailable` | Redis could not return usage for the quota check. Requests resume when Redis is back. |
