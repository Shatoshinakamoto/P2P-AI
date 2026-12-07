# Discovery advertising in the Go gateway — phase 1c

* **Status:** built 2026-11-09. Off by default. Design: [decentralized-network-design.md](decentralized-network-design.md) section 3, [ADR-021](../DECISIONS.md). Uses the format of [decentralized-protocol.md](decentralized-protocol.md); publishes to a [directory](decentralized-directory.md).

## 1. Overview
With `GATEWAY_DISCOVERY_ADVERTISE=on` the Go gateway publishes a signed advertisement about itself to the directories you list, and answers a signed latency probe so that a node can measure the round trip itself. Nodes do not use it yet (phase 1d). Open enrollment and public network access are not part of this slice: `offers_public` is always false and `open` enrollment is refused at start-up.

## 2. How it works
* Every `GATEWAY_DISCOVERY_INTERVAL_SEC` seconds (default 600) the gateway signs a record (valid for one hour) and POSTs it to each directory's `/v1/adverts`. The first publication is at start.
* The record also carries `node_gateway_id` (`GATEWAY_ID`) and `node_public_key` (the node-attach key), which a node pins to attach. Advertising therefore needs the node port (`GATEWAY_NODE_LISTEN` and `GATEWAY_NODE_KEY_FILE`); nothing is published until that port is up.
* The gateway id in the record is the first 40 hex characters of SHA-256 of the discovery public key. It is **not** `GATEWAY_ID`.
* `seq` is the issue time in unix seconds, raised above the previous one if needed, so it keeps rising across restarts without a state file.
* The summary has model names and node counts per trust level (largest provider count of any model, by level), taken from the same catalog routing uses. No node ids, names, addresses, users or keys.
* `GET /v1/probe?nonce=<32 lowercase hex>` returns `{gateway_id, nonce, ts, sig}`. Since ADR-037 P4 (2026-12-01) the
  node port answers it too, so a gateway whose API stays on loopback (the volunteer stack) can name its node port as
  `api`, `attach` and `probe`.
* `GATEWAY_DISCOVERY_TLS_PIN=auto` (ADR-037 P4, added 2026-12-01) adds `tls_pin_sha256`: the SHA-256 of the first
  certificate in `GATEWAY_TLS_CERT`, read again for every advert, so nodes can check a certificate from the
  operator's own CA. Needs `GATEWAY_TLS_CERT`; an unreadable certificate stops that advert.
* `GET /v1/admin/discovery` (admin key) shows the key, the last sequence and the last status per directory.

The Go code builds the same bytes as the TypeScript library; a test compares the advertisement and the probe signature with `decentralized/protocol/vectors/vectors.json`.

## 3. How it is secure
| Control | Reference |
|---|---|
| Its own Ed25519 key file (0600, created O_EXCL), refused if shared with the node, plan, federation or hub key | NIST SP 800-57, CWE-321, CWE-732 |
| Directories and public URLs must be https with no user info, fragment, localhost, private, link-local, metadata or IPv6 literal addresses | CWE-918, CWE-319 |
| Publishing never follows redirects, has a 10 s timeout, ignores the answer body and logs only host and status code | CWE-918, CWE-400, CWE-532 |
| Advertisement carries counts and model names only | NIST AC-4, CWE-200 |
| Probe signs only a 32-hex nonce plus time and id (no signing oracle); one signature per request; behind the pre-auth IP limit; 404 when off | CWE-347, NIST SC-5 |
| Settings are checked at start-up and an invalid one stops the gateway | CWE-20, CWE-636 |
| `reach` relays and rendezvous: 1 to 4 https URLs each, same URL rules as above, no relay names; relay-name endpoints only for this gateway's own id and only with relays listed; `reach` is sent only when configured, so parsers without it are unaffected | CWE-918, CWE-345 |
| `client_access` (listing the gateway for users, [discovery-client-access.md](discovery-client-access.md)): closed value sets, public https URLs only and no relay names, `agent_runs` only with agent runs on, the prompt-logging statement required; sent only when `GATEWAY_DISCOVERY_CLIENT_ACCESS` is not `off` | CWE-451, CWE-918, CWE-20 |
| `tls_pin_sha256` (ADR-037 P4, added 2026-12-01): computed from the served certificate, never typed; inside the signed body, so a directory cannot swap it; an unreadable certificate stops the advert instead of publishing one without the pin; the node-port probe has the same pre-auth limits and 404 when off | CWE-295, CWE-345, CWE-636 |
| `offers` (ADR-037 P3c, added 2026-12-01): exactly `{"sandbox": true}`, sent only when the gateway runs its own sandbox (`GATEWAY_SANDBOX=local` or `GATEWAY_LOCAL_TOOL_PEERS` set); a signed hint, it grants nothing | CWE-20 |

## 4. How to use it
Settings are in [P2P-AI-Gateways/SPEC.md](../../P2P-AI-Gateways/SPEC.md) section 1 and the config wizard group `discovery`.
```
GATEWAY_DISCOVERY_ADVERTISE=on
GATEWAY_DISCOVERY_DIRECTORIES=https://directory.example.org
GATEWAY_DISCOVERY_KEY_FILE=/data/discovery-key
GATEWAY_DISCOVERY_PUBLIC_URL=https://gateway.example.org
GATEWAY_DISCOVERY_ATTACH_URL=https://gateway.example.org:8090
GATEWAY_DISCOVERY_ENROLLMENT=closed   # or approval, or open (see open-enrollment.md)
GATEWAY_DISCOVERY_TLS_PIN=auto        # own-CA certificate: advertise its fingerprint (ADR-037 P4)
# NR-18: directories with DIRECTORY_OPERATOR=on need the operator identity, see operator-identity-and-limits.md
# GATEWAY_DISCOVERY_OPERATOR=on  GATEWAY_DISCOVERY_OPERATOR_ISSUER=https://accounts.example.org ...
# Behind NAT with no port forwarding (ADR-026): leave the two public URLs empty and list relays instead.
# GATEWAY_DISCOVERY_REACH_RELAYS=https://relay.example.org/
# GATEWAY_DISCOVERY_REACH_RENDEZVOUS=https://hub.example.org/
# No relay at all (rendezvous-only, 2026-12-07): rendezvous services plus 1-4 public STUN host:port pairs.
# GATEWAY_DISCOVERY_REACH_STUN=stun.example.org:3478
```
Check: `curl -s "https://gateway.example.org/v1/probe?nonce=$(openssl rand -hex 16)"` and `GET /v1/admin/discovery` with the admin key.

## 5. Dependencies
Go standard library only. No new module.

## 6. Limitations and known risks
* A relayed gateway (relay names as endpoints) is listed by directories, but nodes can reach it only through the connectivity agent (`p2preach`, ADR-026 phase 1). Until a node runs it, the node's probe of such a gateway fails and the gateway is not chosen.
* A hostname that resolves to a private address is not caught by the start-up check; it is caught at connect time: the TypeScript gateway's directory POSTs use `connectLookup` from the protocol library (2026-11-17), and the readers check the resolved address too ([decentralized-protocol.md](decentralized-protocol.md)).
* The summary is self-reported and for ranking hints only; model names reveal what you serve, so leave advertising off if that matters.
* Counts are approximate (largest provider count per level).
* Nodes' trust at your gateway does not change because of discovery.
* With `GATEWAY_DISCOVERY_TLS_PIN=auto`, a new certificate is advertised within one interval, but a node that joined
  with the old pin through the volunteer setup (`--join auto`) must pick again; Go nodes in `discovery: "auto"` follow
  the new pin on their next check.

## 7. Troubleshooting
| Symptom | Cause |
|---|---|
| Start-up error naming `GATEWAY_DISCOVERY_*` | the message names the setting; see section 3 |
| Directory status 409 | an equal or higher `seq` is already stored (clock moved back); it clears when that record expires |
| Directory status 400 | the record failed the directory's checks; compare the public URLs with the rules above |
| Status 0 | no answer: DNS, TLS verification or a 10 s timeout |
| Probe returns 404 | advertising is off |
