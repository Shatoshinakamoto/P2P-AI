# Decentralized main gateway (`decentralized/gateway`)

Phase 4a of the decentralized network ([ADR-021](../DECISIONS.md), [design](decentralized-network-design.md) section 5.1).

## 1. Overview
The maintainer's own gateway, written in TypeScript. Phase 4a is the skeleton: the proven TypeScript gateway
(`P2P-AI-Gateways/TypeScript`, zero runtime dependencies, passes the shared conformance suite) plus the decentralized layer in a new package.
Later slices add projects and persistent memory (4b), load balancing and the cross-gateway admin view (4c).

## 2. How it works
- `DecentralizedGateway extends Gateway` and overrides only `handle`: two extra routes are answered first, everything else goes to the base gateway unchanged,
  so the 129 conformance cases carry over. `python3 P2P-AI-Gateways/conformance/run.py --gateway dts` runs them against this gateway: 129 passed.
- The package links the base gateway and the protocol library with `file:` dependencies (no registry, no new third-party package).
- Discovery advertising (off by default): loads or creates an Ed25519 discovery key (owner-only file), signs an advertisement with the shared protocol library and POSTs it to the directories every `DGW_DISCOVERY_INTERVAL_SEC`, and answers `GET /v1/probe?nonce=` with a signed reply.
- `GET /v1/admin/decentralized` (admin key): discovery id, public key, and the last status per directory.

| Route | Auth | When off |
|---|---|---|
| `GET /v1/probe?nonce=<32 hex>` | none (fixed-form signed answer) | 404 |
| `GET /v1/admin/decentralized` | admin key | 404 |

## 3. How it is secure
- Deny by default: everything is off until `DGW_DISCOVERY_ADVERTISE=on`; a bad value stops start-up (CWE-20, CWE-636).
- The key file is created `0600` with `wx` and refused when group or others can read it; its content is never echoed (CWE-732, CWE-532).
- Only model names and node counts per trust level leave the gateway; node ids and endpoints never do (CWE-200). A test checks this.
- Directory POSTs refuse redirects, time out after 10 s, and only the status code is kept (CWE-918, CWE-601, CWE-400).
- Probe nonces are validated (exactly 32 lowercase hex) before signing (CWE-20); the base gateway's per-IP limiter and lockout apply (CWE-307, CWE-770).
- Same canonical bytes as the Go gateway and the directory, checked by the shared vectors (CWE-347).

## 4. How to use it
```
cd decentralized/protocol && npm ci && npm run build
cd ../../P2P-AI-Gateways/TypeScript && npm ci && npm run build
cd ../../decentralized/gateway && npm ci && npm test && npm run build
GATEWAY_ADMIN_KEY=... GATEWAY_ENROLL_TOKEN=... node dist/src/main.js
```
Add the discovery settings to advertise:
| Setting | Default | Meaning |
|---|---|---|
| `DGW_DISCOVERY_ADVERTISE` | `off` | `on` publishes adverts and answers probes. |
| `DGW_DISCOVERY_DIRECTORIES` | none | 1-8 public https directory URLs. |
| `DGW_DISCOVERY_KEY_FILE` | none | Discovery key (64 hex), created owner-only on first start. Keep it apart from other keys. |
| `DGW_DISCOVERY_PUBLIC_URL` | none | This gateway's public https URL (API and probe). |
| `DGW_DISCOVERY_ATTACH_URL` | public URL | Where nodes enroll. |
| `DGW_DISCOVERY_REGION`, `_TERMS_URL`, `_CONTACT` | empty | Optional labels shown to nodes. |
| `DGW_DISCOVERY_ENROLLMENT` | `closed` | Only `closed` (token enrollment) in this gateway. |
| `DGW_DISCOVERY_INTERVAL_SEC` | `600` | 60-1800. |

## 5. Dependencies
`p2p-gateway` and `p2p-decentralized-protocol` (this repository, `file:` links); dev: `typescript`, `@types/node` as in the other TypeScript packages. `npm audit`: 0 vulnerabilities on 2026-11-09.

## 6. Limitations and known risks
- The base TypeScript gateway registers nodes over HTTP and has no signed node-attach port, so a node cannot auto-attach to it from an advertisement yet; the advert uses the discovery id and key for the node identity fields and enrollment stays `closed`.
- No federation hub or member, no projects, no memory, no admin aggregation yet (phases 4b, 4c).
- Phase 4a runs on cloud tests; the Windows run is part of the batched PC pass.

## 7. Troubleshooting
- `configuration error: DGW_...`: the named setting is missing or invalid.
- `discovery key file must not be readable by group or others`: `chmod 600` the file.
- Probe answers 404: discovery is off.
