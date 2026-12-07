# Discovery directory (`decentralized/directory`) — phase 1b

* **Status:** built 2026-11-09. Design: [decentralized-network-design.md](decentralized-network-design.md) section 5.3, [ADR-021](../DECISIONS.md). Uses the [protocol library](decentralized-protocol.md).

## 1. Overview
A small HTTP service that stores signed gateway advertisements and lists them. It helps nodes and gateways find each other. It is **not a trust anchor**: it cannot forge a record, only hide or delay one, and clients verify every record themselves. Anyone can run one. Nothing starts it by default and no gateway or node talks to it yet.

## 2. How it works
| Route | Behaviour |
|---|---|
| `POST /v1/adverts` | body is one advertisement (`application/json`, at most 4096 bytes). Verified with `verifyAdvert`. 200 stored, 400 invalid (error code in body), 409 `stale_seq` (same or lower `seq`), 413 too large, 415 wrong content type, 507 directory full, 429 rate limited, 401 `operator_required` for a Dev-Orchestrator advert without a valid operator token (ADR-039 M5) |
| `GET /v1/adverts` | `{"adverts": [text, ...], "operator_verified": [id, ...]}` of unexpired records, ordered by gateway id, with an `ETag` and `If-None-Match` (304) support. `operator_verified` (ADR-039 M5) lists the advert ids published with a valid operator token, never the person; older readers ignore it |
| `GET /healthz` | `{"ok":true}` |

State is in memory and rebuilt as gateways re-publish (records live at most 24 hours), so the directory needs no disk. Per gateway id only the highest `seq` is kept.

## 3. How it is secure
| Control | Reference |
|---|---|
| Only advertisements that pass signature, id, shape, endpoint and time checks are stored | CWE-345, CWE-290 |
| Higher `seq` wins, equal or lower refused (replay) | CWE-294 |
| Record cap (default 5000): a full directory refuses new ids but lets known gateways refresh, so an attacker cannot evict others | CWE-770 |
| Body cap 4 KiB, 5 s body timeout, per-source token bucket with bounded memory (a full map drops its oldest key and is never cleared). A "source" is an IPv4 address or an IPv6 /64 (`rateKey`, 2026-12-03, P7-S3), because one IPv6 client usually holds a whole /64 | NIST SC-5, CWE-400, CWE-770 |
| The directory never fetches a URL from a record (no SSRF); no cookies, no CORS; `nosniff`, `no-store` | CWE-918 |
| Advertisement text is never logged; errors are a machine code only | CWE-532, CWE-209 |
| Binds to loopback by default; TLS belongs at the reverse proxy | NIST SC-8, CM-7 |

## 4. How to use it
```
cd decentralized/directory
npm ci && npm test
DIRECTORY_LISTEN=127.0.0.1:8787 npm start
```
| Environment variable | Default | Meaning |
|---|---|---|
| `DIRECTORY_LISTEN` | `127.0.0.1:8787` | `host:port` to listen on. Use a reverse proxy with TLS in front of a public directory |
| `DIRECTORY_MAX_RECORDS` | 5000 | maximum distinct gateways kept |
| `DIRECTORY_RATE_PER_MIN` | 60 | requests per minute per source address (burst equals the rate) |
| `DIRECTORY_OPERATOR`, `DIRECTORY_OPERATOR_ISSUER`, `DIRECTORY_OPERATOR_AUDIENCE`, `DIRECTORY_OPERATOR_KEYS` | off | NR-16: require a signed-in operator token (`X-P2P-Operator`) on every publish; see [operator-identity-and-limits.md](operator-identity-and-limits.md) |
| `DIRECTORY_MAX_PER_OPERATOR`, `DIRECTORY_MAX_ORCH_PER_OPERATOR` | 3, 1 | NR-17: gateway ids and Dev-Orchestrators one signed-in person holds (0 = off) |
| `DIRECTORY_ORCH_WITHOUT_OPERATOR` | refuse | ADR-039 M5: `refuse` lists a Dev-Orchestrator only with a valid operator token (401 `operator_required` otherwise); `allow` is INSECURE, DEV ONLY / private networks; any other value stops start-up (exit 2) |
| `DIRECTORY_RATE_LIMITS` | on | NR-17 switch: `off` lifts the per-source token bucket and the per-source and per-person caps (INSECURE, DEV ONLY / private networks) |
| `DIRECTORY_MAX_PER_SOURCE` | 20 | distinct gateway ids one source address may hold at once (0 = no limit); over it a publish gets 429 `source_limit`. Behind a proxy set `DIRECTORY_TRUST_PROXY=1` and `DIRECTORY_TRUSTED_PROXIES` so the real address is counted |
| `DIRECTORY_TLS_CERT`, `DIRECTORY_TLS_KEY` | none | PEM certificate and key files, set together. When set, the directory serves HTTPS itself (TLS 1.2 or newer); when empty, it serves plain HTTP for a TLS-terminating reverse proxy. A missing or unreadable file stops start-up. Container image: [../files/directory-image.md](../files/directory-image.md) |
| `DIRECTORY_TRUST_PROXY` | 0 | `1` reads the source from the proxy's header. It needs `DIRECTORY_TRUSTED_PROXIES`, or start-up stops (2026-12-03, finding P7-S1: before, the leftmost `X-Forwarded-For` entry from any peer was believed, and that entry is client-controlled) |
| `DIRECTORY_TRUSTED_PROXIES` | empty | Up to 32 IPs or CIDR prefixes (no `/0`): the only peers whose forwarded address is believed (`src/client_ip.ts`, same rule as the Go gateway's `client_ip.go`) |
| `DIRECTORY_CLIENT_IP_HEADER` | `x-forwarded-for` | `x-forwarded-for` (read right to left: the rightmost entry that is not a trusted proxy), `cf-connecting-ip` or `x-real-ip` (exactly one address) |
| `DIRECTORY_REACH_RENDEZVOUS` | `off` | `on` (ADR-026 phase 3b, 2026-11-17) also serves the reach rendezvous on `/v1/reach/*`: hole-punch signaling for gateways behind NAT ([reach-rendezvous.md](reach-rendezvous.md)). Needs `DIRECTORY_TLS_CERT`/`KEY`, or `DIRECTORY_TRUST_PROXY=1` with `DIRECTORY_TRUSTED_PROXIES` behind a TLS proxy (its tokens are secrets, CWE-319). The source address also drives its candidate filter, which is why forwarded addresses are believed only from the listed proxies |
| `DIRECTORY_REACH_RENDEZVOUS_HOST` | empty | `host[:port]` registrations must sign; empty uses the request's `Host` header. Set it when a proxy rewrites `Host` |
| `DIRECTORY_REACH_RENDEZVOUS_MAX` | 1024 | rendezvous registrations at once |

No setting holds a secret. Invalid values stop the start with exit code 2.

## 5. Dependencies
Dev only: `typescript` ^5.6, `@types/node` ^22, locked with hashes. `npm audit` 2026-11-09: 0 vulnerabilities. No runtime dependencies.

## 6. Limitations and known risks
No TLS in the process; one process, in memory; the rate limit is per source address and a distributed flood is a job for the proxy; a directory can hide records (clients should use several). Records carry self-reported summaries only.

## 7. Troubleshooting
| Symptom | Cause |
|---|---|
| 409 `stale_seq` | the publisher must increase `seq` on every new advertisement |
| 400 `bad_endpoint` | the record has a non-HTTPS or private endpoint |
| 507 `full` | raise `DIRECTORY_MAX_RECORDS` or run another directory |
| All requests 429 behind a proxy | set `DIRECTORY_TRUST_PROXY=1` and the proxy's address in `DIRECTORY_TRUSTED_PROXIES` |
