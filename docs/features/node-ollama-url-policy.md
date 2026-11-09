# Node `ollama_url` policy (SSRF defence)

## 1. Overview

Every node drives its provider's own Ollama through `ollama_url`. Before this change any `http(s)://` URL was
accepted (the Python and TypeScript nodes did not check it at all), so a mistaken or tampered config value, or the
`P2P_NODE_OLLAMA_URL` environment variable a container fills it from, could make the node:

- call the cloud metadata service (`169.254.169.254`, `metadata.google.internal`) and leak instance credentials;
- reach other services on the host or its network;
- send every prompt to a stranger's server on the internet and trust whatever it answers.

That is server-side request forgery (CWE-918). The policy, specified in
[NODE-SPEC section 10.1](../../P2P-AI-Nodes/spec/NODE-SPEC.md), now runs in all five nodes (Python, TypeScript, Go,
Rust, C++) and is checked against the same 94 shared conformance vectors (`spec/vectors.json`, key `ollama_url`).

## 2. How it works

```mermaid
flowchart LR
  cfg[node.json ollama_url + ollama_allow_remote] --> parse[Strict URL grammar]
  parse -->|IP literal / metadata name| deny1[Refuse at start, exit 2]
  parse -->|ok| client[Ollama client]
  client --> dns[Resolve host on every connection]
  dns --> check{Every address: blocked / local / remote}
  check -->|local, or remote + allow_remote + https| connect[Connect to that exact address]
  check -->|none pass| deny2[Request fails closed]
```

Two checks, both fail closed:

1. **At start (config load).** The URL must match a small grammar that every language implements by hand, not with a
   URL library, so that no two languages read a string differently: `http://` or `https://`, a host, an optional
   port, and an empty path or `/`. No userinfo (`user@`), query, fragment, `%`-escapes, backslashes, spaces or control
   characters. A numeric host must be a strict dotted quad (`127.1`, `2130706433`, `0x7f.0.0.1` and `010.0.0.1` are
   refused because resolvers read them differently). Well-known metadata host names are refused. An IP literal must
   pass the address check below.
2. **At every connection.** The node resolves the host itself, checks every address, and connects only to an
   address that passed. Because the check runs on the address actually used, a DNS answer that changes after start-up
   (DNS rebinding) cannot redirect the node.

| Class | Ranges | Allowed |
|---|---|---|
| blocked | `0.0.0.0/8`, `169.254.0.0/16`, `224.0.0.0/4`, `240.0.0.0/4`, `100.100.100.200`, `168.63.129.16`, `::`, `fe80::/10`, `ff00::/8`, `fd00:ec2::254` | never |
| local | `127.0.0.0/8`, `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `::1`, `fc00::/7` | always |
| remote | everything else, including CGNAT `100.64.0.0/10` | only with `ollama_allow_remote: true` **and** `https://` |

IPv4-mapped (`::ffff:a.b.c.d`) and NAT64 (`64:ff9b::a.b.c.d`) addresses are judged as their embedded IPv4 address.

Where it lives:

| Language | Policy | Connect-time hook |
|---|---|---|
| Python | `p2pnode/netpolicy.py` | `Http(addr_policy=...)` connects a pre-checked socket |
| TypeScript | `src/netpolicy.ts` | `lookup` option on the request (`policyLookup`) |
| Go | `internal/node/netpolicy.go` | `net.Dialer.Control` on the resolved address |
| Rust | `src/netpolicy.rs` | `ureq` `Resolver` (`PolicyResolver`) |
| C++ | `src/netpolicy.cpp` | `resolve_allowed` + httplib `set_hostname_addr_map`, a fresh client per request |

## 3. How it is secure

- **Threat:** an attacker who can influence the node config or its environment (or poison DNS) wants the node to
  call internal or external endpoints. **Controls:** allow-list of address classes, deny metadata always, refuse
  ambiguous URL forms, check after resolution, fail closed.
- CWE-918 (SSRF), CWE-20 (input validation), CWE-367 (check/use race, closed by checking the address used),
  CWE-319 (clear text across the internet: remote requires https).
- NIST SP 800-53 SC-7 (boundary protection), SI-10 (input validation); OWASP ASVS V12.6 / SSRF prevention
  cheat sheet; OWASP API Security Top 10 API7:2023 (SSRF).
- The gateway URL is not covered: it is expected to be remote.

This follows the standards above; it is not by itself an assessment or certification against them.

## 4. How to use it

Nothing changes for the supported layouts: `http://127.0.0.1:11434`, `http://ollama:11434` (Compose service),
`http://host.docker.internal:11434` and LAN addresses keep working.

A remote Ollama (a different machine on the internet) needs both of these in `node.json`:

```json
{
  "ollama_url": "https://ollama.example.org:11434",
  "ollama_allow_remote": true,
  "ollama_tls": { "ca_file": "ollama-ca.pem", "client_cert_file": "", "client_key_file": "", "pin_sha256": "" }
}
```

(`ollama_tls` is honoured by the Go node only today; the others use the system trust store.)

## 5. Dependencies

None added. Each language uses its standard library (Python `ipaddress`/`socket`, Node `net`/`dns`, Go `net/netip`,
Rust `std::net` plus the existing `ureq` 2.12.1 resolver trait, C++ `getaddrinfo`/`inet_pton` plus the existing
cpp-httplib 0.62.0). No dependency versions changed, so no new CVE check was needed.

## 6. Limitations and known risks

- The C++ Ollama client is plain HTTP only, so `ollama_allow_remote` has no effect there (remote needs https).
- `ollama_allow_remote` is a `node.json` key; `deploy/node-native-entrypoint.sh` does not set it from the
  environment, so a container node is always local-only. That is the intended default.
- A host on a private range is trusted as "local". On a shared LAN, other machines in `10.0.0.0/8` etc. are reachable;
  keep provider Ollama on loopback or a private Docker network.
- The metadata name list is short; the address check (link-local block) is what really stops metadata access.

## 7. Troubleshooting

| Error at start | Meaning | Fix |
|---|---|---|
| `ollama_url points at a cloud metadata service` | host is a metadata name | use your Ollama's address |
| `ollama_url address is not allowed ...` | public IP or blocked range | use a local address, or set `ollama_allow_remote: true` with `https://` |
| `ollama_url has an ambiguous numeric host` | `127.1`, decimal or hex address | write a normal dotted quad, e.g. `127.0.0.1` |
| `ollama_url must not have a path` | URL ends in `/api` or similar | give only `scheme://host:port` |
| request errors `... resolved only to addresses the node policy does not allow` | the name resolves to a public or blocked address | fix DNS or `/etc/hosts`, or allow remote with https |
