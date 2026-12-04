# P2P-AI-Master-Gateway: private plan

Status: **accepted 2026-11-21**: the maintainer chose the recommended answers M1-M7 (Go gateway as the open root hub
plus a registry here; `decentralized/` copied, protocol stays public; project-run Stuns first). Phase 2 (the opt-out
switches on public gateways and nodes) is built in the public repository. Phase 3 is under way here: the registry and
the local test run are built (2026-11-21); per the maintainer, the master is tested locally first and moved to the
real domain later on another machine. The Go gateway is the root hub, so `decentralized/gateway` is not copied. Public design and threat model:
`docs/features/master-gateway-design.md` and ADR-032 in the public P2P-AI repository. This page holds the parts that
stay private: what lives in this repository, how it is hosted, and who holds the keys. It names no real host, address
or secret; those go in the secrets manager and the operator's notes, never here.

## 1. What this repository will hold

| Folder | What | From |
|---|---|---|
| `master/registry/` | **Built 2026-11-21.** Stuns sign-up (`POST /v1/stuns/register`) with a live STUN probe, master-signed lists (`GET /v1/stuns`, `GET /v1/gateways`), adverts, rate limits: [master-registry.md](master-registry.md) | started from P2P-AI `decentralized/directory` |
| `master/web/` | The master's website and admin views (copied 2026-11-21, not wired yet) | copy of P2P-AI `decentralized/web` |
| `master/local/` | **Built 2026-11-21.** The whole master on one machine for local test runs: [local-test-run.md](local-test-run.md) | new |
| `deploy/` | **Built 2026-11-21.** Compose for one server: Go root hub, registry, Stuns, `cloudflared` (named or quick tunnel), `master-init.sh`: [master-deploy.md](master-deploy.md) | new |
| `docs/` | This page, runbooks, key ceremonies | new |

`decentralized/protocol` is **not** copied: all five public nodes and the Go gateway build against it, so the master
pins a public P2P-AI commit and uses it from there (M4). Copies record the source commit in a `SOURCE.md` and keep the
Apache-2.0 `LICENSE` and `NOTICE`.

## 2. Hosting on Cloudflare

| Piece | Cloudflare mode | Why |
|---|---|---|
| Master HTTPS API and website (`master.<domain>`) | proxied (orange cloud), ideally through a Cloudflare Tunnel so the server opens no inbound port | TLS at the edge, DDoS protection, WAF rate rules; the tunnel means no port forwarding on the master host |
| Federation member links (long-lived WebSocket/HTTP2) | proxied | Cloudflare closes idle connections after about 100 s, so members send a keep-alive at least every 60 s |
| P2P-AI-Stuns (`stun1.<domain>` ...) | **DNS-only (grey cloud)** with the server's own public IP | STUN is UDP 3478; Cloudflare's normal proxy does not carry it |

Origin hardening: the origin accepts only the tunnel (no public listener), runs rootless Podman or Docker with
`cap_drop: ALL`, read-only root, non-root users (CIS Docker 5.x); TLS 1.2+ between Cloudflare and origin with
"Full (strict)".

Open items for Pheonix: the domain name, where the master server runs (VPS or a home machine behind the tunnel), and
2+ small public-IP hosts for the first P2P-AI-Stuns.

## 3. Keys (NIST SP 800-57)

| Key | Where | Use |
|---|---|---|
| Master root key (Ed25519) | offline, encrypted backup in two places, Pheonix only | signs the online key's certificate and key-change records; never on the server |
| Master online signing key | secrets manager on the master host, file mode 0600, non-root service user | signs `/v1/stuns`, `/v1/gateways` and hub commands; rotated every 90 days |
| Hub TLS | Cloudflare edge certificate + origin certificate | transport only |
| Cloudflare API token | secrets manager, least privilege (DNS edit for the one zone, tunnel) | deploy only |

The apps ship the **root public key** (M7); a list is valid only when signed by an online key that the root certified
and that is not expired. Losing the online key = publish a revocation signed by the root and ship nothing new (the revocation list is not built
yet; until then a stolen online key works at most until its certificate ends, 120 days at most, usually 90).

## 4. Order of work

1. **Done 2026-11-21.** Copy `decentralized/{directory,web}` here with `SOURCE.md` (commit pin), dependency audit
   (`npm audit`), and HistoryTest evidence in this repository's `HistoryTest/`.
2. **Done 2026-11-21.** Registry service with tests (fake gateways and fake Stuns servers, signature, expiry, rate-limit cases).
3. **Done 2026-11-21 (native).** Local test run of the whole layout (`master/local/master_local.py`).
4. **Done 2026-11-21 (loopback).** Compose deploy with `cloudflared` profiles, `master-init.sh`, and the local test
   against the containers ([master-deploy.md](master-deploy.md)). The quick-tunnel test is next, on Pheonix's machine
   (the cloud test network blocks trycloudflare.com).
5. Live (Pheonix, on another machine): one master, two Stuns servers, a volunteer gateway with sharing on and one with it off (the off one must send
   nothing to the master).

No releases until the maintainer lifts the release pause (2026-11-21).
