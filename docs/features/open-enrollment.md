# Open enrollment (gateway side)

Phase 3a of the decentralized network ([ADR-021](../DECISIONS.md), [design](decentralized-network-design.md)).

## 1. Overview
By default a node needs the gateway enrollment token (`GATEWAY_ENROLL_TOKEN`) to attach. With open enrollment a node may attach
**without** the token. This is what lets a node that found a gateway through discovery attach with no shared secret. It is off by
default and bounded.

## 2. How it works
`GATEWAY_NODE_OPEN_ENROLLMENT=true` makes `POST /v1/node/hello` accept a missing or wrong token. The rest of the handshake
(Ed25519 proof of key possession) is unchanged. Such a peer is marked `open`:
- It is always routed at trust level `public`, whatever `GATEWAY_NODE_TRUST` or an approval says.
- At most `GATEWAY_NODE_OPEN_MAX` (default 20, 1..1000) open peers exist at once, counting unfinished hellos. Past that, hello returns 503 `registry_full`.
- A peer that attached with the token cannot be replaced by a tokenless hello for the same key (no downgrade or hijack of its session slot).
- `GATEWAY_NODE_REQUIRE_APPROVAL` still applies if on.
- Token holders are not limited by the open cap.

`GATEWAY_DISCOVERY_ENROLLMENT=open` and `GATEWAY_NODE_OPEN_ENROLLMENT=true` must be set together, so an advertisement never
describes a different door than the real one.

## 3. How it is secure
- Opt-in, default off, fail closed: wrong config (no node port, with `GATEWAY_NODE_ALLOWED_PEERS`, bad cap) stops start-up (CWE-636).
- Public trust only: a stranger never gets `trusted` work or the ability to read private prompts (CWE-269, CWE-306; see [trust levels](gateway-trust-levels.md)).
- Bounded (CWE-770, NIST SC-5); failed hellos still feed the per-IP failure limiter only for token failures when open is off.
- No downgrade of token sessions (CWE-287).
- Advertised enrollment matches reality (CWE-451).

## 4. How to use it
```
GATEWAY_NODE_LISTEN=0.0.0.0:8090            # with TLS
GATEWAY_NODE_OPEN_ENROLLMENT=true
GATEWAY_NODE_OPEN_MAX=20
GATEWAY_DISCOVERY_ENROLLMENT=open           # only when advertising
```
Open nodes appear in the admin node list with trust `public`. Only requests whose key allows `min_trust: public` reach them.

## 5. Dependencies
None new. CVE check: not applicable (no new package).

## 6. Limitations and known risks
- Anyone can attach up to the cap and occupy slots (availability only); raise the cap or turn on approval to manage this.
- Open nodes are untrusted: they can return wrong answers. Do not rely on them for anything needing integrity.
- The node side (`discovery: auto` using no token) is not built yet (phase 2c); until then open enrollment helps nodes that are configured with an empty token only if their code allows it.

## 7. Troubleshooting
- 401 on hello: open enrollment is off, or the key already has a token session.
- 503 `registry_full`: the open cap is reached; wait or raise `GATEWAY_NODE_OPEN_MAX`.
- Start-up error about allow-list: remove `GATEWAY_NODE_ALLOWED_PEERS` or turn open enrollment off.
