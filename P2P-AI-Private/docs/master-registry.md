# Master registry (`master/registry`)

Status: built 2026-11-21 (ADR-032 phase 3), tested in local runs only. Not deployed yet.

## 1. Overview

The registry is the part of the master gateway that knows **which P2P-AI-Stuns servers exist** and hands the apps a
list they can trust. It also keeps the public directory's job of collecting signed gateway adverts. The master's
root federation hub (the public Go `federation-hub` command) runs beside it; the registry does not route work.

## 2. How it works

```mermaid
sequenceDiagram
  participant S as P2P-AI-Stuns server
  participant R as Master registry
  participant A as App (desktop, gateway)
  S->>R: POST /v1/stuns/register (signed by the server's key, every <= 15 min)
  R->>R: check signature, allow-list, seq, host form; resolve; every address public?
  R->>S: one STUN Binding request (UDP, random transaction id)
  S-->>R: Binding success with that id
  R-->>S: 200 (listed until the registration expires)
  A->>R: GET /v1/stuns
  R-->>A: {list, sig, cert, cert_sig}
  A->>A: root key (pinned) -> cert -> online key -> list; refuse if anything fails
```

### Endpoints

| Method and path | Who | Answer |
|---|---|---|
| `GET /healthz` | anyone | `{ok: true}` |
| `POST /v1/adverts`, `GET /v1/adverts` | gateways, anyone | as the public directory (`docs/features/decentralized-directory.md` in P2P-AI) |
| `POST /v1/stuns/register` | Stuns servers | 200 `{ok}`; 400 `malformed`/`bad_sig`/`expired`/`bad_host`; 403 `not_allowed`; 409 `stale_seq`; 413; 415; 422 `probe_failed`; 429 `rate_limited`/`source_limit`/`probe_busy`; 507 `full` |
| `GET /v1/stuns` | anyone | signed `stuns_list`; items `{host, port, operator: project|volunteer}`, project servers first; 503 when no online key is set |
| `GET /v1/gateways` | anyone | signed `gateways_list`; items are the stored advert texts (each still signed by its gateway) |

### Formats

Every signature is Ed25519 over a prefix plus the public protocol's canonical JSON (sorted keys, no spaces, integers
only).

* Registration, prefix `P2PSTUNS-REG-V1\n`: exactly `{v: 1, kind: "stuns_register", public_key, host, port, seq,
  issued_at, expires_at, sig}`. `public_key` and `sig` are base64. `host` is a lower-case name or IPv4 literal.
  `expires_at - issued_at` <= 900 s, `issued_at` within 300 s of the registry's clock, `seq` higher than the last one.
* Online key certificate, prefix `P2PMASTER-CERT-V1\n`: `{v: 1, kind: "online_key_cert", online_public_key,
  not_before, not_after}`, at most 120 days, signed by the root key (`cert_sig`).
* List, prefix `P2PMASTER-LIST-V1\n`: `{v: 1, kind, issued_at, expires_at, items}`, valid one hour, signed by the
  online key (`sig`). The document is `{list, sig, cert, cert_sig}`. `verifyMasterList` in `src/signed.ts` is the
  reference check; the desktop's Rust check (phase 5) must give the same answers on `tests/master.test.ts` cases.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| Forged or replayed Stuns entry | signed registration, short life, increasing `seq` | CWE-345, CWE-294 |
| Anyone lists a server (M6 says project first) | only `REGISTRY_STUNS_KEYS` unless `REGISTRY_STUNS_OPEN=true`; open entries say `volunteer` | NIST AC-3 |
| Registry used to reach internal hosts | every resolved address must be public (`addressBlocked`, any blocked address refuses all) | CWE-918, CWE-367 |
| Registry used to flood a host with UDP | one 20-byte probe, at most one per target per minute, per-source request limit | CWE-406, NIST SC-5 |
| Fake STUN answer | must come from the probed address and port, carry the magic cookie and our random transaction id | RFC 8489, CWE-330 |
| Forged list | root -> online key certificate -> list, pinned root key, expiry on both | CWE-347, NIST SC-12, SP 800-57 |
| Stolen online key | 120-day certificate at most; the root (offline) stops renewing it | NIST SP 800-57 §5.3 |
| Memory exhaustion | record cap (256), per-source cap (4 keys), 4 KiB bodies, 5 s read timeout | CWE-770, CWE-400 |
| Key files readable by others | refused at start; keytool writes 0600 with no overwrite | CWE-732 |
| Unsigned list served by mistake | no online key = 503, never an unsigned list | CWE-345 |

`REGISTRY_ALLOW_PRIVATE=1` turns the address checks off. It is **INSECURE, DEV ONLY**, for local runs on loopback, and
the registry logs a warning when it is on. This page does not by itself make the registry compliant with any
standard; that needs an assessment.

## 4. How to use it

```bash
master/scripts/sync_protocol.sh ../P2P-AI          # the public protocol at PROTOCOL_PIN
cd master/registry && npm ci && npm test
# Keys (the root on an offline machine; see docs/master-gateway.md section 3):
npm run keytool -- new-key /secure/root.seed
npm run keytool -- new-key /run/secrets/online.seed           # prints the online public key
npm run keytool -- cert /secure/root.seed <online-pub-b64> 90 online.cert.json
npm run keytool -- new-key stuns1.seed                         # on each Stuns server; its public key goes in REGISTRY_STUNS_KEYS
REGISTRY_ONLINE_KEY_FILE=/run/secrets/online.seed REGISTRY_ONLINE_CERT_FILE=online.cert.json \
  REGISTRY_STUNS_KEYS=<stuns1-pub-b64> DIRECTORY_LISTEN=127.0.0.1:8787 npm start
```

### Settings

| Name | Default | Allowed | Description and security |
|---|---|---|---|
| `DIRECTORY_LISTEN` | `127.0.0.1:8787` | host:port | Loopback by default; behind the Cloudflare tunnel in production |
| `DIRECTORY_TLS_CERT` / `_KEY` | empty | PEM files | Serve HTTPS directly (TLS 1.2+); empty behind the tunnel |
| `DIRECTORY_TRUST_PROXY` | `0` | `0`, `1` | `1` behind a proxy you run. Needs `DIRECTORY_TRUSTED_PROXIES`, or start-up stops |
| `DIRECTORY_TRUSTED_PROXIES` | empty | up to 32 IPs or CIDR prefixes, no `/0` | The only peers whose forwarded client address is believed (`src/client_ip.ts`, a port of the hub's `client_ip.go`, CWE-348) |
| `DIRECTORY_CLIENT_IP_HEADER` | `x-forwarded-for` | `x-forwarded-for`, `cf-connecting-ip`, `x-real-ip` | Where the proxy puts it. X-Forwarded-For is read right to left (the rightmost untrusted entry); Compose sets `cf-connecting-ip` |
| `DIRECTORY_RATE_PER_MIN` | `60` | >= 1 | Requests per minute per source |
| `DIRECTORY_MAX_RECORDS`, `DIRECTORY_MAX_PER_SOURCE` | `5000`, `20` | >= 1 | Advert caps |
| `REGISTRY_ONLINE_KEY_FILE` | empty | 0600 file, 64 hex | **Secret** (secrets manager). With the certificate: serves the signed lists |
| `REGISTRY_ONLINE_CERT_FILE` | empty | JSON from `keytool cert` | Public. Must be for the online key and not expired; warns 14 days before the end |
| `REGISTRY_STUNS_KEYS` | empty | base64 keys, commas | The project's own Stuns servers |
| `REGISTRY_STUNS_OPEN` | `false` | `true`, `false` | `true` lets volunteers' Stuns servers sign up (M6), marked `volunteer` |
| `REGISTRY_ALLOW_PRIVATE` | `0` | `0`, `1` | **INSECURE, DEV ONLY**: loopback and private addresses |

## 5. Dependencies

None at run time beyond Node.js 20+ built-ins and the public protocol (pinned). Build: `typescript` and
`@types/node` from the copied lockfile (`npm audit` 2026-11-21: 0 vulnerabilities).

## 6. Limitations and known risks

* IPv6 literals are refused; use a host name with AAAA records (the first resolved address is probed).
* The probe proves the server answers STUN, not that it answers everyone; a server can stop answering until its
  registration expires (at most 15 minutes).
* `GET /v1/gateways` lists adverts, which gateways send only with `GATEWAY_DISCOVERY_ADVERTISE=on`. Listing every
  master member automatically is a later step.
* State is in memory: after a restart the lists fill again within one registration interval.

## 7. Troubleshooting

* 403 `not_allowed`: the server's public key is not in `REGISTRY_STUNS_KEYS` (and `REGISTRY_STUNS_OPEN` is false).
* 422 `probe_failed`: UDP to the server's port is blocked, or the server is down. Behind Cloudflare the Stuns record
  must be DNS-only (grey cloud).
* 429 `probe_busy`: that address was probed less than a minute ago; send the next registration later.
* 503 on `/v1/stuns`: no online key and certificate configured.

## 8. Test evidence

* Unit and route tests: `npm test` (20 tests, 7 of them new for the master) and `npm audit` (0 vulnerabilities): [HistoryTest/runs/2026-11-21_153224Z_master-local_eb8fab4](../HistoryTest/runs/2026-11-21_153224Z_master-local_eb8fab4/RUN.md).
* Local master run: see [local-test-run.md](local-test-run.md) section 8.
