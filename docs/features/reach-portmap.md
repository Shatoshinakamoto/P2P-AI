# Router port mapping with PCP and NAT-PMP (ADR-026 phase 4)

## 1. Overview

A gateway behind a home router can ask that router to forward one UDP port to it, if the router speaks **PCP**
(Port Control Protocol, RFC 6887) or its older form **NAT-PMP** (RFC 6886). The connectivity agent (`p2preach serve`)
does this for its hole-punch socket when you turn it on with `--portmap`. The mapped public address becomes the
first punch candidate.

Why it helps: a mapped port accepts packets from any sender. So a punch now also works when the **other** side is
behind a symmetric NAT (a new public port for every destination), which plain hole punching cannot get through. Before
this phase such pairs always fell back to the relay.

It is **opt-in** and **off by default** (Pheonix's decision Q4a: PCP and NAT-PMP, opt-in, no UPnP-IGD). It is rank 3 of
the connectivity ladder in [nat-traversal-design.md](nat-traversal-design.md#3-the-connectivity-ladder).

## 2. How it works

```mermaid
sequenceDiagram
  participant A as gateway agent (serve --portmap auto)
  participant R as home router (PCP / NAT-PMP :5351)
  participant Rel as relay or rendezvous
  participant B as dialer behind a symmetric NAT
  A->>R: PCP MAP UDP <punch port>, lifetime 600 s, random nonce
  R-->>A: mapped to <public ip>:<port>, lifetime
  Note over A: mapped address = first candidate
  B->>Rel: punch offer
  Rel->>A: offer
  A->>Rel: signed answer (mapped address first)
  Rel->>B: answer
  B->>R: QUIC Initial from any port to the mapped address
  R->>A: forwarded (the mapping accepts any sender)
  A-->>B: QUIC handshake, verified against the gateway key
  Note over A,R: renew at half-life; on stop: lifetime 0 (delete)
```

* Code: `P2P-AI-Nodes/Go/internal/reach/portmap.go`; wired into the punch socket in `punch.go` (`udpPeer.pm`,
  `startPunchServer`) and `tunnel.go` (`TunnelConfig.PortMap`).
* **Router address.** `--portmap auto` reads the IPv4 default route from `/proc/net/route` (Linux). Or give the
  router's private IPv4 address. Requests go to that address, UDP port 5351.
* **PCP first, NAT-PMP second.** The agent sends a 60-byte PCP MAP request (version 2, protocol UDP, its punch
  socket's port, suggested external port the same, a 12-byte random nonce kept for the agent's life). A NAT-PMP-only
  router answers with version 0 "unsupported version" (RFC 6887 section 9). The agent then asks for the external
  address (opcode 0) and a UDP mapping (opcode 1). The protocol that worked is used for renewals and the delete.
* **Retries.** 3 tries per protocol with doubling waits (250 ms, 500 ms, 1 s). A router that does not answer is asked
  again after 10 minutes. A lost lease is retried after 30 s, doubling up to 5 minutes.
* **Lease.** 600 s asked; a longer grant is clamped to 600 s; a grant under 60 s is refused. Renewed at half its
  lifetime; deleted with lifetime 0 when the agent stops (SIGTERM or Ctrl-C). `RunTunnel` waits for the delete, up to
  2 s, before it returns.
* **Candidates.** The mapped address comes first, then the STUN-mapped address (when different), then up to 3 LAN
  addresses. The list is signed in the answer as before.

## 3. How it is secure

Threat model (risk R9 of the design, "router mapping opens the home network"):

| Threat | Control | Standard |
|---|---|---|
| A mapping exposes a service of the home network | Only the punch socket's own UDP port is ever mapped. That socket speaks only QUIC with TLS 1.3, verified against the gateway key, and forwards only the operator's `--forward` ports. No TCP port, no range, no other host | NIST SC-7, AC-6; CWE-441 |
| A hole stays open after the agent is gone | Short lease (600 s, clamped), renewed by the running agent only, deleted on a clean stop | NIST SC-7, CM-7 |
| Requests leave the LAN, or go to an attacker-chosen host | The router must be a private (RFC 1918) or CGNAT IPv4 address; the `auto` result is checked the same way | CWE-918 |
| Forged or stray router replies | A connected UDP socket (the kernel drops anything not from the router's address and port); exact sizes, version, opcode, result code, the PCP nonce, protocol and internal port are checked | CWE-345, CWE-20 |
| A bad mapped address becomes a candidate | It must pass the usual candidate rules (no unspecified, multicast, link-local, loopback); a private or CGNAT answer means a second NAT and is dropped | CWE-918 |
| Flooding the router | At most 3 tries per protocol per attempt, then backoff | CWE-400 |
| Address leaks in logs | Logs carry the protocol and lifetime, never an address | CWE-532 |
| Router UPnP stacks' history of flaws | UPnP-IGD is not implemented (decision Q4a) | NIST CM-7 |

The PCP nonce comes from `crypto/rand` (NIST SP 800-90A CSPRNG). The router is still trusted to forward honestly; a
malicious router can always drop or redirect traffic, which the QUIC TLS pin turns into a failed path, never a
forged one.

## 4. How to use it

Native agent on the gateway host (the host's own network):

```bash
# Ask the default router; relay stays the fallback.
p2preach serve --relay https://relay.example.org/ --key-file /data/discovery-key \
  --forward 8090=127.0.0.1:8090 --portmap auto
# Name the router when there is no default route to read (not Linux, or several routes).
p2preach serve --relay https://relay.example.org/ --key-file /data/discovery-key \
  --forward 8090=127.0.0.1:8090 --portmap 192.168.1.1
```

Look for `reach portmap kind=map outcome=ok proto=pcp lifetime=600s` in the log. Flag details:
[commands/p2preach.md](../commands/p2preach.md#serve-router-port-mapping---portmap-phase-4).

**Not in a Docker bridge.** In the volunteer Compose setup the agent sits behind Docker's own NAT, so a mapping on the
home router would point at the Docker host, not the agent. The volunteer setup therefore does not offer `--portmap`
yet; it will come with the desktop app's native agent (phase 5 and 6).

## 5. Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| Go standard library | go1.27.4 | UDP, `crypto/rand`, `/proc/net/route` parsing | govulncheck clean (2026-11-17) |
| `miniupnpd-nftables` (TEST ONLY, in `deploy/Dockerfile.punch-test`) | 2.3.10-r0 (Alpine 3.24) | the PCP/NAT-PMP router of the e2e test | 2026-11-17: OSV.dev lists six Alpine advisories for miniupnpd, all fixed at or before 2.3.10-r0 (the newest, CVE-2026-5720, CVSS 4.0 AV:A SOAPAction parsing in the UPnP HTTP part, fixed in 2.3.10-r0; UPnP is off in the test anyway). Not in CISA KEV (catalog 2026.11.13) |
| `nftables` (TEST ONLY) | Alpine 3.24 | the test router's miniupnpd chains | not separately looked up (Alpine signed package, test image only) |

No new Go module.

## 6. Limitations and known risks

* IPv4 only. An IPv6 host usually needs no mapping; PCP over IPv6 can be added if a need shows up.
* Only the gateway agent maps. The dialer does not, which is enough: a mapped gateway accepts the dialer from any port.
* Two symmetric NATs, or a router without PCP and NAT-PMP, still use the relay.
* A double NAT (the router's own public address is private or CGNAT) is detected and the mapping is skipped.
* After a crash the mapping lives until its lease ends (at most 10 minutes).
* Many routers ship with NAT-PMP or PCP off; the user has to turn it on in the router.

## 7. Troubleshooting

| Log line | Cause | Fix |
|---|---|---|
| `kind=map outcome=failed ... does not answer PCP or NAT-PMP` | the router has neither, or it is off | turn on NAT-PMP/PCP in the router, or leave `--portmap off` |
| `--portmap auto needs Linux` | no `/proc/net/route` | give the router address |
| `the default router is not a private address` | the host has a public default gateway | no mapping is needed or possible; `--portmap off` |
| `router granted only Ns` | the router's minimum lease is very short | raise the router's minimum lifetime |
| `the router is behind another NAT` | double NAT (for example a provider router in front) | use the outer router's mapping, or the relay |

## 8. Test evidence

* Unit tests (fake PCP and NAT-PMP router on loopback): map, fallback to NAT-PMP, nonce and size checks, lease clamp,
  refusal of short leases, fail-closed without a router, delete on stop, `/proc/net/route` parsing, candidate order.
* [HistoryTest/runs/2026-11-17_084400Z_reach_b73cc5f](../../HistoryTest/runs/2026-11-17_084400Z_reach_b73cc5f/RUN.md): PC, Docker Desktop, `--scenario all` including
  `portmap` (real miniupnpd on router A, NAT B symmetric), 66 of 66.
* [HistoryTest/runs/2026-11-17_082900Z_reach_8691cfd](../../HistoryTest/runs/2026-11-17_082900Z_reach_8691cfd/RUN.md): the first PC try (fail): the mapping and the delete
  worked, the punch did not, because Docker's host masquerade on the test `wan` rewrote forwarded flows (fixed in the
  test network, not the product).
* [HistoryTest/runs/2026-11-17_084755Z_reach_26eb878](../../HistoryTest/runs/2026-11-17_084755Z_reach_26eb878/RUN.md): cloud, the Nodes Go module with `-race`, vet, gofmt and
  govulncheck.
