# Python node: built-in relay dial (ADR-026 phase 2b, part 1)

Status: **part 1 built 2026-11-17** (the relay path). Part 2, a direct QUIC path through both NATs from Python, is
next. Design: [nat-traversal-design.md](nat-traversal-design.md), sections 4.6 and 9, phase 2b. Asked for by the
TandemForge interop thread (Pheonix, D8 "both": ship `p2preach` first, then a native Python dial side).

## 1. Overview

A gateway behind NAT is reached at `https://<gateway id>.reach.p2p-ai.invalid:PORT` through one of its relays. Until
now the Python node needed a separate `p2preach dial` process for that, with `gateway_dial` pointing at it. TandemForge
embeds the Python node and so had to ship and start that extra binary.

With the new `reach` block in `node.json`, the Python node does the relay dial itself, in the same process. It uses
only the Python standard library. No extra binary or package is needed.

## 2. How it works

```mermaid
sequenceDiagram
    participant H as Node HTTP client (httpx.Http)
    participant F as RelayForwarder (127.0.0.1, random port)
    participant R as Relay (p2preach relay)
    participant G as Gateway agent (p2preach serve) and gateway
    H->>F: TCP connect (gateway_dial-style loopback)
    F->>R: TLS (relay certificate verified)
    F->>R: DIAL <gateway id> <port>
    R-->>F: OK (or ERR <code>)
    H->>G: the node's own TLS, end to end through F and R
```

* `p2pnode/reach.py` holds `RelayForwarder`. When `reach.relays` is set, the node starts it at start-up on
  `127.0.0.1` with a port chosen by the system. The node's HTTP client sends the gateway connection there, exactly as
  with `gateway_dial`.
* For each connection, the forwarder tries the relays in order:
  1. It opens TLS to the relay, verified against the system roots or `reach.ca_file`.
  2. It sends `DIAL <id> <port>` and reads the answer line byte by byte, so no byte after `OK` is lost.
  3. It then copies bytes both ways.
* Inside, the node's normal TLS checks the relay name, the CA and the pins (`tls.ca_file`, `tls.pin_sha256`). The
  relay never sees clear text.
* The wire format is the Go agent's, defined in `P2P-AI-Nodes/Go/internal/reach/relayproto.go`, so any `p2preach relay`
  and `p2preach serve` work unchanged.
* Log lines use the Go agent's shape (`p2preach dial outcome=ok path=relay bytes_up=... ms=...`), so the desktop
  Connectivity page and the operator's tools read both alike.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| A config or advert points the node at an internal service | Relay URLs: `https` only, no userinfo, path, query or fragment; a literal address must be public unless `allow_private_relay`; never unspecified, multicast, link-local (cloud metadata) or reserved; never a relay name | CWE-918, CWE-20 |
| A man in the middle at the relay | TLS 1.2 minimum to the relay with full verification; the node's own TLS to the gateway (CA, relay name, pins) runs end to end and is unchanged | CWE-295, CWE-319, NIST SC-8 |
| The forwarder becomes an open relay for the LAN | Binds 127.0.0.1 only; the gateway id and port are fixed at start, so a local caller cannot choose another destination | CWE-441, NIST SC-7 |
| A relay stalls or floods | A 15 s deadline covers connect, handshake and answer; the answer line is at most 256 bytes; 64 local connections at once; an idle pair is closed after 5 minutes | CWE-400, CWE-770 |
| Relay text in logs | Only an allow-listed error code (`[a-z_]{1,32}`, else `unknown`) or the error class is logged, never an address | CWE-117, CWE-532 |
| A wrong type turns a switch on | Strict types (`allow_private_relay` must be a JSON boolean); relays only for a relay-name `gateway_url`, never with `gateway_dial` or `discovery: "auto"` | CWE-1287, CWE-441 |
| A failure falls back to something weaker | Fail closed: a refused or failed relay closes the local connection | NIST SC-24 |

Other local programs can also connect to the loopback port. They get only what `p2preach dial` already gives: a TCP
path to the gateway's allowed port, where they still need the node's TLS, token and keys. This follows the project's
standards; it is not a compliance claim.

## 4. How to use it

In `node.json` (the gateway operator's join file gives these values):

```json
{
  "gateway_url": "https://<40 hex gateway id>.reach.p2p-ai.invalid:8090",
  "tls": {"ca_file": "gateway-ca.pem", "pin_sha256": "<64 hex>"},
  "reach": {
    "relays": ["https://relay.example.org/"],
    "ca_file": "",
    "allow_private_relay": false
  }
}
```

| Key | Type | Default | Allowed | Security impact |
|---|---|---|---|---|
| `reach.relays` | list of strings | `[]` (off) | 0 to 4 distinct `https://host[:port][/]` URLs; needs a relay-name `gateway_url` | Where the node's encrypted gateway traffic goes; public hosts only by default |
| `reach.ca_file` | string | `""` (system roots) | a PEM bundle path | Which CAs may sign the relay's certificate; keep it to the relay operator's CA |
| `reach.allow_private_relay` | boolean | `false` | `true`, `false` | `true` allows relays on private or loopback addresses (LAN relays, tests). Leave it off on the internet |

Leave `gateway_dial` empty when `reach.relays` is set; the two are refused together.

## 5. Dependencies

None added: `socket`, `ssl`, `threading` and `urllib.parse` from the Python standard library. Part 2 (QUIC punching)
will add `aioquic`, and its CVE check will be recorded then.

## 6. Limitations and known risks

* Relay path only: every byte goes through the relay. The direct QUIC path (part 2) is not built yet, and
  `p2preach dial --punch` is still the way to get it.
* `reach.rendezvous` is not read yet; it comes with part 2.
* `discovery: "auto"` still joins only gateways without a relay. Relay-name gateways found by discovery are a
  follow-up.
* TandemForge's vendored copy of `p2pnode` gets this module with its next `scripts/sync_p2pnode.py`.

## 7. Troubleshooting

| Error | Meaning and fix |
|---|---|
| `reach.relays needs gateway_url https://<gateway id>.reach.p2p-ai.invalid:PORT` | Relays apply only to a gateway behind a relay; copy `gateway_url` from the join file |
| `use reach.relays or gateway_dial, not both` | Remove `gateway_dial` (and stop the separate `p2preach dial`) |
| `relay address not allowed` | The relay is a private or loopback address; set `allow_private_relay` only for a LAN relay |
| log `p2preach dial outcome=failed err=no_gateway` | The gateway agent is not registered at the relay: start the gateway's `p2preach serve` |
| log `err=SSLCertVerificationError` | The relay's certificate is not trusted: check `reach.ca_file` |

## 8. Test evidence

* `tests/test_reach.py`, 27 of 27, including interop with `p2preach relay` and `p2preach serve` built from the same
  commit; the whole Python node suite, 952 passed, 7 skipped
  ([run](../../HistoryTest/runs/2026-11-17_124717Z_node-python_8703dd3/RUN.md)); after merging main (workspace tools),
  27 of 27 and 969 passed ([run](../../HistoryTest/runs/2026-11-17_125153Z_node-python_ddcfc2b/RUN.md)).
