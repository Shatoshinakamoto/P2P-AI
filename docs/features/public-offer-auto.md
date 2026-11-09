# Public network, offer side: the gateway picks the hub (GATEWAY_PUBLIC_OFFER)

Phase 3d of the decentralized network ([ADR-021](../DECISIONS.md), [design](decentralized-network-design.md) section 4.2). Builds on [public-offer.md](public-offer.md).

## 1. Overview
Joining the public network used to need a fixed hub address and pinned hub keys copied from an advertisement. With `GATEWAY_PUBLIC_OFFER=on` the gateway finds
the hub itself: it reads the signed advertisements in the directories you list, keeps those that offer a hub, measures the round trip to each, and joins one
of the fastest at random. Off by default.

## 2. How it works
```mermaid
flowchart LR
  D[directories] -->|adverts| V[verify each advert]
  V --> F[drop self, denylist, no hub]
  F --> P[signed latency probe, median of N]
  P --> R[rank fastest first]
  R -->|random among best TOP| B[bind: hub_url + hub_public_key]
  B --> M[open member: tokenless join, public trust]
```
- Advert checks are the same as in the nodes: strict JSON, Ed25519 over canonical JSON, gateway id derived from the key, expiry, https-only public endpoints.
- The latency is **measured here** with the advertised key's signed probe; the number in no advert is trusted.
- One of the best `GATEWAY_PUBLIC_OFFER_TOP` hubs is chosen with the system random source so offering gateways do not all pile onto one hub.
- The hub key comes only from the verified advert and is pinned for the session. The hub id learned at hello must not change.
- After 5 failed rounds in a row, or at once on a refusal, a bad answer or a changed hub id, the gateway drops the hub, avoids it for 10 minutes and picks again.
- No hub found: the member waits with exponential backoff (`no_hub_found` in `/v1/admin/federation`); it never falls back to anything else.

## 3. How it is secure
- Discovery gives no trust: a discovered hub is joined at public trust, work for it runs only on nodes that opted in (`serve_public_network`), and the signed command carries the origin (CWE-345, CWE-807).
- Forged, expired, duplicate-key, float, oversized or unknown-field adverts are refused (CWE-20, CWE-347); a swapped hub address or key breaks the signature (CWE-345).
- Directory and probe connections refuse loopback, private, link-local and metadata addresses after name resolution, never follow redirects, cap size and time (CWE-918, CWE-400); TLS verification is on (CWE-295).
- Fixed hub settings (`GATEWAY_FEDERATION_URL`, `_HUB_KEYS`, `_CA_FILE`, `_TLS_PIN_SHA256`) together with `PUBLIC_OFFER` are a start-up error, so an old pin cannot quietly weaken or override a discovered hub (CWE-636).
- The gateway never joins itself or a denylisted id.

## 4. How to use it
```
GATEWAY_FEDERATION=on
GATEWAY_FEDERATION_OPEN=true
GATEWAY_FEDERATION_KEY_FILE=/data/fed-member.key
GATEWAY_FEDERATION_MIN_NODE_TRUST=public
GATEWAY_PUBLIC_OFFER=on
GATEWAY_PUBLIC_OFFER_DIRECTORIES=https://dir.example.org
```
| Setting | Default | Meaning |
|---|---|---|
| `GATEWAY_PUBLIC_OFFER` | `false` | Pick the hub from discovery. Needs `FEDERATION=on` and `FEDERATION_OPEN=true`. |
| `GATEWAY_PUBLIC_OFFER_DIRECTORIES` | none | 1-8 public https directory URLs. |
| `GATEWAY_PUBLIC_OFFER_DENYLIST` | none | Gateway ids (40 hex) never joined. |
| `GATEWAY_PUBLIC_OFFER_PROBES` | `3` | Probes per candidate (1-10); the median counts. |
| `GATEWAY_PUBLIC_OFFER_TOP` | `3` | Join one of this many fastest hubs at random (1-10). |

## 5. Dependencies
Go standard library only. No CVE check needed for new packages.

## 6. Limitations and known risks
- Ranking uses latency only; capacity and quota ranking come with the consume side (later phase 3 work).
- A hub that is fast but unfair to its members can only be avoided by the denylist for now.
- The hub choice is made again only after failures, not on a timer.

## 7. Troubleshooting
- `no_hub_found`: no directory answered, or no verified advert offers a hub; check the directory URLs and that a hub gateway advertises `GATEWAY_DISCOVERY_HUB_URL`.
- `GATEWAY_PUBLIC_OFFER picks the hub itself`: unset the fixed hub settings named in the message.
