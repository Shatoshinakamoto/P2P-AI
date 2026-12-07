# Operator-run TURN for UDP-blocked networks (ADR-026 phase 7)

Status: **built 2026-12-07** (Go only: `p2preach`, the Go gateway's in-process agent and the Go node). Requested by
Pheonix on 2026-12-07 ("A and B": skip TURN in the network-reach work, plan and build operator-run TURN in its own
thread) and decided on the same day: **"Both, lending first"**, so a gateway can lend short-lived TURN credentials to
nodes, and a node can also use its own operator's TURN server. Everything here is **off by default**.

Related: [nat-traversal-design.md](nat-traversal-design.md) (the connectivity ladder, section 4.6),
[native-reach.md](native-reach.md) (the in-process agent), [commands/p2preach.md](../commands/p2preach.md).

## 1. Overview

Hole punching (phase 2) needs UDP. Some networks block UDP entirely (many offices, schools, hotels, some mobile
carriers). Until now such a node or gateway had two ways left: the TCP relay, and the phase 4b TLS-over-TCP direct path
(which needs a reachable TCP port on the gateway side). A **rendezvous-only gateway** (option C, no relay) had no path
at all for a node whose network blocks UDP.

TURN (RFC 8656) is the standard answer: a server with a public address that relays UDP for a client, and the client may
reach the TURN server itself over UDP, TCP or TLS on port 443. P2P-AI now uses **TURN servers that operators run
themselves** (for example coturn) as one more candidate on the existing direct path:

* **Gateway TURN.** A gateway keeps an allocation on its operator's TURN server and offers the relayed address as a
  signed punch candidate. Any node that can send UDP reaches it, even when the gateway's own network blocks UDP.
* **Lending (the default way for nodes).** A node on a UDP-blocked network asks the gateway for TURN access; a gateway
  with lending on answers with **short-lived credentials** for its own TURN server, signed with the gateway's key. The
  node allocates there over TCP or TLS and dials QUIC to the gateway's relayed candidate. The node needs no TURN server
  and no secret.
* **The node's own TURN.** A node whose operator runs TURN allocates there itself and offers its relayed address; the
  gateway probes and permits it.

## 2. How it works

```mermaid
sequenceDiagram
  participant N as Node (UDP blocked)
  participant R as Relay or rendezvous
  participant G as Gateway agent
  participant T as Operator's TURN server
  G->>T: Allocate (TURN REST credential, renewed before expiry)
  T-->>G: relayed address A
  N->>R: offer {cands, turn_lend: true [, turn_cands]}
  R->>G: punch {cands, turn_lend [, turn_cands]}
  G-->>R: answer {cands + A, turn: {urls, username, credential}, sig}
  R-->>N: answer (signature covers candidates and the lent credential)
  N->>T: Allocate over TCP/TLS with the lent credential
  N->>T: QUIC to A (TLS 1.3, pinned to the gateway key)
  T->>G: relayed datagrams
```

1. **Credentials.** Both sides make TURN REST credentials (draft-uberti-behave-turn-rest; coturn `use-auth-secret`):
   username `<unix expiry>:<random label>`, password `base64(HMAC(secret, username))`. The shared secret is read from a
   file and never leaves the operator's machine. Lifetime 2 min to 1 h (default 10 min); allocations are replaced at
   80 % of it, and the old one closes when its credential expires.
2. **Candidates.** The gateway appends each allocation's relayed address to its punch candidates (at most 8 in all).
   The answer's Ed25519 signature covers it, as every candidate (risk R1).
3. **Lending.** A dialer sets `turn_lend` in its offer. A gateway with lending on, within its rate budget and allow-list,
   returns `turn: {urls, username, credential}`. The signature then also covers the text
   `P2PREACH-TURN-V1\n<urls>\n<username>\n<credential>`, so no relay or rendezvous can swap the server. The gateway
   also permits its own relayed address on its allocation: the node's allocation on the same server gets a relayed
   address from the same server, so their datagrams meet inside the operator's server.
4. **Own TURN.** A dialer with its own TURN offers its relayed address in `turn_cands` (at most 2). Relays and
   rendezvous services check them (canonical, public). A gateway that runs TURN, or whose operator turned on
   `TURNPeers`, checks them against its peer allow-list, echoes them in the signed `peer` list, probes them and permits
   them on its allocations.
5. **Racing.** The dialer races the direct dial from its UDP socket (QUIC and phase 4b TCP), QUIC from its own TURN
   allocation and QUIC from a borrowed allocation. The first verified handshake wins; the rest close. The path is
   reported as `turn` (`Dialer.Path`, the `path=turn` log field, the desktop Connectivity page).

Protocol fields (all optional, so older agents are unaffected; a rendezvous service older than this change refuses a
connect that carries them, see section 6):

| Message | Field | Meaning |
|---|---|---|
| offer, punch, rendezvous connect and offer | `turn_cands` | 0-2 `ip:port` relayed addresses of the dialer's own TURN |
| offer, punch, rendezvous connect and offer | `turn_lend` | the dialer asks for lent TURN access |
| answer | `turn` | `{"urls": [...], "username": "...", "credential": "..."}`, covered by the signature |

Code: `P2P-AI-Nodes/Go/internal/reach/turn.go` (TURN client side, credentials, gateway allocations, lending, dialer
allocations), `punch.go` (answer and dial), `relayserver.go` and `rendezvous.go` (field checks). The directory's TypeScript rendezvous
(`decentralized/directory/src/rendezvous.ts`, also copied into the master registry) takes the same two fields with the
same rules since 2026-12-07.

## 3. How it is secure

| Threat | Control | Standard |
|---|---|---|
| Long-lived credentials leak from a node or a relay | Only time-limited TURN REST credentials ever cross the network; the secret stays in a file on the operator's host; lent credentials live at most the operator's TTL | NIST IA-5(1), ASVS V2.10, CWE-798 |
| Secret exposure on the host | Secret from a file only (never a flag or environment value); refused if group- or world-writable; never logged; error texts are fixed | CWE-214, CWE-732, CWE-532 |
| A relay swaps the lent TURN server for its own | The lent URLs and credential are inside the gateway's Ed25519 answer signature; expired or oversized loans are refused | CWE-345, CWE-347 |
| SSRF: a hostile gateway or a typo aims an agent at a private network | TURN hosts must resolve to public IPv4 addresses (never private, CGNAT, loopback, link-local, multicast); traffic through an allocation goes only to public candidates | CWE-918 |
| Reflection: dialers make the gateway spray probes | `turn_cands` at most 2, canonical, public; deny by default (a gateway accepts them only with TURN on or `TURNPeers`); operator CIDR allow-list; the same bounded 1-byte probes and punch budget as every candidate | CWE-406, NIST SC-5 |
| Lent credentials used as an open UDP relay | Lending off by default, rate-limited (10 per minute), CIDR allow-list; the operator should also restrict peers on the TURN server (section 4.3) | CWE-441, NIST AC-3 |
| Man in the middle on the TURN leg | `turns:` uses verified TLS 1.2+ (system roots or a CA file); and whatever the TURN leg, the payload is QUIC with TLS 1.3 pinned to the gateway key, and the node's own TLS inside | CWE-295, NIST SC-8 |
| Resource exhaustion | At most 4 TURN servers; 6 s allocate deadline; the punch server's QUIC connection and stream caps also cover TURN listeners | CWE-400, CWE-770 |

**Accepted risk (SECURITY-LOG 2026-12-07):** TURN's message integrity and the TURN REST password are HMAC-SHA-1 by
protocol (RFC 8489 section 14.5; coturn `use-auth-secret`). CLAUDE.md bans SHA-1 for security uses; NIST SP 800-131A
Rev. 2 still allows HMAC-SHA-1. It only protects a short-lived login to the TURN server; the stricter controls are
applied around it (`turns:` recommended, everything inside is TLS 1.3 end to end).

Writing code to these standards does not make a deployment compliant by itself; formal compliance needs an assessment.

## 4. How to use it

### 4.1 Run a TURN server (coturn example)

```ini
# /etc/turnserver.conf (coturn). Comments explain each line's security effect.
listening-port=3478
tls-listening-port=443            # turns: on 443 passes most UDP-blocking firewalls
cert=/etc/coturn/fullchain.pem    # a public certificate for the TURN host name
pkey=/etc/coturn/privkey.pem
realm=turn.example.org
use-auth-secret                   # TURN REST: time-limited credentials only
static-auth-secret-file=/etc/coturn/secret   # hypothetical path; or static-auth-secret=<from your secrets manager>
no-cli                            # no telnet admin port
no-multicast-peers
denied-peer-ip=0.0.0.0-0.255.255.255
denied-peer-ip=10.0.0.0-10.255.255.255
denied-peer-ip=100.64.0.0-100.127.255.255
denied-peer-ip=127.0.0.0-127.255.255.255
denied-peer-ip=169.254.0.0-169.254.255.255
denied-peer-ip=172.16.0.0-172.31.255.255
denied-peer-ip=192.168.0.0-192.168.255.255
user-quota=4                      # allocations per credential
total-quota=200
```

Put the same secret in a file on the gateway (mode 0600). Check the option names against your coturn version's
`turnserver.conf` man page; whether a secret-file option exists depends on the version.

### 4.2 Gateway

`p2preach serve`:

```sh
p2preach serve --relay https://relay.example.org/ --key-file gw.key --forward 8090=127.0.0.1:8090 \
  --turn turns:turn.example.org:443 --turn-secret-file /etc/p2p/turn-secret --turn-lend
```

Go gateway in-process agent:

```sh
GATEWAY_REACH_SERVE=on GATEWAY_REACH_SERVE_RELAY=https://relay.example.org \
GATEWAY_REACH_SERVE_TURN=turns:turn.example.org:443 \
GATEWAY_REACH_SERVE_TURN_SECRET_FILE=/etc/p2p/turn-secret \
GATEWAY_REACH_SERVE_TURN_LEND=on ./gateway
```

| Name | Type | Default | Allowed | Description and security |
|---|---|---|---|---|
| `GATEWAY_REACH_SERVE_TURN` / `--turn` | list | empty (off) | 0-4 `turn:HOST[:PORT][?transport=udp\|tcp]` or `turns:HOST[:PORT]` | TURN servers this operator runs. Needs punching. Hosts must be public (CWE-918) |
| `GATEWAY_REACH_SERVE_TURN_SECRET_FILE` / `--turn-secret-file` | path | empty | a file of 16-512 bytes, not writable by others | The TURN servers' shared secret. Required with TURN. Keep it in a secrets store; never in a flag or environment value |
| `GATEWAY_REACH_SERVE_TURN_TTL` / `--turn-ttl` | duration | `10m` | `2m`-`1h` | Credential lifetime. Shorter limits a leaked loan; longer means fewer re-allocations |
| `GATEWAY_REACH_SERVE_TURN_CA_FILE` / `--turn-ca` | path | empty | PEM bundle | CA for `turns:` servers with a private CA. Empty = system roots |
| `GATEWAY_REACH_SERVE_TURN_LEND` / `--turn-lend` | enum / bool | `off` | `off`, `on` | Lend short-lived credentials to nodes that ask. Restrict peers on the TURN server too (4.1) |
| `GATEWAY_REACH_SERVE_TURN_LEND_ALLOW` / `--turn-lend-allow` | list | empty (any) | 0-32 canonical CIDR prefixes, none broader than /8 (IPv4) or /16 (IPv6) | Lend only to nodes whose public address is inside |
| `GATEWAY_REACH_SERVE_TURN_PEERS` / `--turn-peers` | enum / bool | `off` | `off`, `on` | Accept nodes' own TURN candidates without running TURN here (always on with TURN) |
| `GATEWAY_REACH_SERVE_TURN_PEER_ALLOW` / `--turn-peer-allow` | list | empty (any public) | as above | Accept nodes' TURN candidates only inside these prefixes (the TURN providers you expect) |

### 4.3 Node

Borrowing (no TURN of your own), node.json:

```json
{
  "reach": {
    "relays": ["https://relay.example.org"],
    "turn": { "borrow": true }
  }
}
```

The node's own TURN:

```json
{
  "reach": {
    "relays": ["https://relay.example.org"],
    "turn": {
      "urls": ["turns:turn.example.net:443"],
      "secret_file": "/etc/p2p/node-turn-secret",
      "ttl_s": 600,
      "borrow": true
    }
  }
}
```

| Key | Type | Default | Allowed | Description |
|---|---|---|---|---|
| `reach.turn.borrow` | bool | `false` | | Ask the gateway for lent TURN access with every punch |
| `reach.turn.urls` | list | `[]` | 0-4 `turn:`/`turns:` URLs | This node operator's own TURN servers |
| `reach.turn.secret_file` | path | empty | as for the gateway | Required with `urls` |
| `reach.turn.ttl_s` | integer | `600` (0) | 120-3600 | Credential lifetime |
| `reach.turn.ca_file` | path | empty | PEM bundle | CA for `turns:` servers, own and borrowed |

`reach.turn` needs `reach.relays` or `reach.rendezvous`, or `discovery: "auto"` (there it is the one `reach` key you
keep in the file; it carries over to every picked gateway). It needs `reach.punch` (default on).

`p2preach dial` takes `--turn`, `--turn-secret-file`, `--turn-ttl`, `--turn-ca` and `--turn-borrow` with the same
meaning.

## 5. Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| github.com/pion/turn/v4 | v4.1.4 | RFC 8656 TURN client (and a server for tests only) | OSV.dev 2026-12-07: none |
| github.com/pion/stun/v3 | v3.1.7 (bumped from v3.0.1) | STUN messages for pion/turn | v3.0.1 had GHSA-34rh-wp3j-6cxc (malformed XOR-MAPPED-ADDRESS panic); v3.1.7 clean on OSV.dev 2026-12-07 |
| github.com/pion/dtls/v3 | v3.1.16 (bumped from v3.0.7) | pulled in by pion/turn's server side | v3.0.7 had GHSA-7c2r-jhm9-43vf; v3.1.16 clean on OSV.dev 2026-12-07 |
| github.com/pion/logging, transport/v4, transport/v5, randutil, github.com/wlynxg/anet | as in go.sum | pion support packages | OSV.dev 2026-12-07: none |
| github.com/quic-go/quic-go | v0.65.0 | QUIC over the relayed socket | unchanged |

## 6. Limitations and known risks

* The relayed path adds the TURN server's round trip and bandwidth; the TURN operator pays for that traffic.
* **Lending relies on one TURN relay address.** The gateway permits its own relayed IP; a coturn with several
  `relay-ip` values may hand the node another one, and then lending fails over to the other paths. Use one relay IP.
* TURN credentials cannot name the peer: a borrower can relay to any address the TURN server allows. Restrict peers on
  the server (section 4.1) and keep lending rate-limited and allow-listed.
* The TURN server sees who talks to whom and when (metadata), never content.
* When a credential expires, connections on that allocation end and the node re-punches (or falls back to the relay).
  Long streams may see one reconnect per lifetime; raise `ttl` if that matters.
* A rendezvous service older than this change refuses a connect that carries `turn_cands` or `turn_lend` (it rejects
  unknown fields); the dialer then uses its next relay or rendezvous. Update rendezvous services first: the Go hub and
  gateway services from P2P-AI PR 688, the directory (TypeScript) one from 2026-12-07.
* IPv4 TURN servers only; DTLS TURN (`turns:` over UDP) is not supported.
* The volunteer Docker node (p2pegress) does not punch, so it gets no TURN; use the Go node or `p2preach dial`.

## 7. Troubleshooting

| Log line | Meaning and fix |
|---|---|
| `reach turn kind=allocate ... err="reach: TURN allocation refused"` | Wrong secret, expired clock or a quota on the TURN server. Check the secret file and the host clock (NTP) |
| `... err="reach: TURN server must have a public IPv4 address"` | The TURN host resolves to a private address. Use its public name |
| `... err="reach: TLS to the TURN server failed"` | The `turns:` certificate does not match the host name or is from an unknown CA; set the CA file |
| `reach turn kind=lend outcome=refused:allow_list` / `refused:rate` | The node is outside the lend allow-list, or more than 10 loans in a minute |
| `reach punch kind=answer outcome=refused:turn_candidates` | A node offered TURN candidates that are private, too many, or outside the peer allow-list |
| node path stays `relay` with `borrow` on | The gateway does not lend (lending off, no allocation), or the node's network blocks TCP to the TURN port too |

## 8. Test evidence

* Cloud run, Go node module `internal/reach` (12 TURN tests with an in-process pion TURN server over UDP and TCP,
  plus the whole package with `-race`), `internal/node`, `cmd/p2preach`, and the Go gateway packages:
  [HistoryTest/runs/2026-12-07_091427Z_turn_97fd410](../../HistoryTest/runs/2026-12-07_091427Z_turn_97fd410/RUN.md) (pass: reach 12/12 TURN tests and the package with -race, node, p2preach, gateway `./...`, desktop connectivity 12/12); after merging main: [HistoryTest/runs/2026-12-07_092117Z_turn-merged_ea84097](../../HistoryTest/runs/2026-12-07_092117Z_turn-merged_ea84097/RUN.md) (pass); on main after PR 687: [HistoryTest/runs/2026-12-07_092555Z_turn-merged_daa64a6](../../HistoryTest/runs/2026-12-07_092555Z_turn-merged_daa64a6/RUN.md) (pass).
* A PC run against a real coturn is still to come (the cloud-first merge policy of 2026-12-07).
