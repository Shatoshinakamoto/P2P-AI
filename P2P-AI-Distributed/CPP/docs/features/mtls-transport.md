# mTLS data-plane transport (MtlsTransport + MtlsListener)

## 1. Overview
Worker-to-worker activation frames travel over TCP. `PlainTcpTransport` is plain text and DEV ONLY. `MtlsTransport` (client) and `MtlsListener` (server) carry the same frames over **TLS 1.3 with mutual certificate authentication**, so each side proves its identity with a certificate issued by the cluster CA before any frame is exchanged.

Source: `runtime/include/p2pgpu/mtls_transport.hpp`, `runtime/src/mtls_transport.cpp`. Peer identity: `runtime/include/p2pgpu/spiffe_id.hpp`. Tests: `runtime/tests/test_mtls.cpp` (ctest `mtls_loopback`, 31 cases including the send deadline, the two-stage protocol over mTLS, the `p2p_stage_worker` accept loop and the SPIFFE identity rules; shared fixtures in `runtime/tests/stage_test_rig.hpp`). Built when CMake finds OpenSSL (`P2PGPU_ENABLE_MTLS=ON`, the default) on a POSIX host.

## 2. How it works
```mermaid
sequenceDiagram
  participant A as Worker A (MtlsTransport)
  participant B as Worker B (MtlsListener)
  B->>B: listen(cfg, "0.0.0.0" or IP, port)
  A->>B: TCP connect (connect_timeout_ms)
  A->>B: TLS 1.3 ClientHello (SNI = dialed IP)
  B->>A: server cert (SAN IP:..., URI:spiffe://TD/peer/node-b)
  A->>A: chain to CA, SAN covers dialed IP, SPIFFE id == expected_peer_id, trust domain (if set)
  A->>B: client cert (SAN URI:spiffe://TD/peer/node-a)
  B->>B: chain to CA, not revoked (CRL), SPIFFE id == expected_peer_id (if set), trust domain (if set)
  A-->>B: activation frames (encrypted, both directions)
```
* **Client:** `initialize(cfg)` then `connect(ip, port, timeout)`. The handshake is bounded by the timeout. On success `peer_identity()` returns the `<id>` of the server certificate's SPIFFE ID.
* **Server:** `listen(cfg, bind_ip, port)` (port 0 = ephemeral, read it back with `port()`), then `accept(timeout_ms)`. That call returns a connected `MtlsTransport` only after the client certificate verifies. Use `peer_identity()` on the result for authorization.
* After the handshake, sockets are non-blocking. `recv()` keeps one overall deadline across internal TLS records such as TLS 1.3 session tickets. `send(data, n, send_timeout_ms)` loops until every byte is written or the deadline (default 10 s) passes. On timeout the session is closed, because OpenSSL cannot abandon a partly written record.
* **Peer identity.** The id comes from the certificate's URI SAN, which must hold exactly one URI, a SPIFFE ID `spiffe://<trust-domain>/peer/<id>`. The trust domain is `[a-z0-9._-]{1,255}` and the id is `[A-Za-z0-9._-]{1,128}`. The subject CN is ignored. A certificate with no URI SAN, two URI SANs, two SAN extensions, a malformed SPIFFE ID (uppercase scheme, port, user info, query, fragment, percent-encoding, dot segments, another path than `/peer/<id>`, an embedded NUL byte) or, when `trust_domain` is set, another trust domain fails the handshake on the side that checks it. These are the SPIFFE ID and X.509-SVID rules, so certificates from SPIRE or cert-manager's SPIFFE CSI driver work when their path is `/peer/<id>`.
* `peer_identity()` overrides `Transport::peer_identity()`, so protocol code can read the verified peer id through `Channel::transport_peer_identity()`. The two-stage protocol (sharded-inference.md) requires it to equal the plan's peer id.

## 3. How it is secure
| Threat | Control | Reference |
|---|---|---|
| Eavesdropping or tampering on the wire | TLS 1.3 only, no downgrade | CWE-319, NIST SC-8, SC-13, SP 800-52r2 |
| Impersonating a worker | Mutual certificates, chain to a pinned CA, SPIFFE peer id bound to `expected_peer_id` | CWE-287, CWE-295, NIST IA-3 |
| A certificate whose free-text CN or a second name claims another identity | The identity is the one URI SAN only, parsed strictly (no CN fallback, no second URI, no second SAN extension, no NUL bytes); optional pinned trust domain | CWE-295, CWE-290, CWE-170, RFC 9525 |
| Valid certificate for a different host | SAN must cover the dialed IP (`SSL_set1_host`, no partial wildcards) | CWE-297 |
| Stolen or retired worker certificate | CRL loaded **and enforced** (`X509_V_FLAG_CRL_CHECK`). `check_crl` without `crl_path` fails closed | CWE-299 |
| Client that never sends a certificate | Server uses `SSL_VERIFY_FAIL_IF_NO_PEER_CERT`. The listener refuses to start with `verify_peer=false` | CWE-287 |
| Slowloris, a silent peer, or a peer that stops reading | Handshake bounded by `SO_RCVTIMEO`/`SO_SNDTIMEO`. `recv()` and `send()` each have one overall poll deadline | CWE-400, NIST SC-5 |
| A node with a valid certificate joining another node's session | Stage protocol binds the certificate's SPIFFE peer id to the signed plan's peer id on both sides | CWE-287, CWE-290, NIST IA-3 |
| Peer drop crashes the process | `SIGPIPE` is blocked per thread around every OpenSSL I/O call, so a vanished peer gives EPIPE, not process termination | CWE-400, CWE-248 |
| fd leaks into child processes | `FD_CLOEXEC` on listening and accepted sockets | CWE-403 |
| Key material in logs | Error details are OpenSSL reason strings only | CWE-209 |
| Hard-coded keys | Certificates and keys are loaded from configured paths | CWE-321 |

`expected_peer_id` empty on the listener means "any peer the CA issued". Authorization of `peer_identity()` is then the caller's job (deny by default, ASVS V4.1.1).

## 4. How to use it
```cpp
p2pgpu::MtlsTransport::Config c;
c.ca_cert_path     = "/etc/p2p/ca.pem";       // cluster CA (trust anchor)
c.client_cert_path = "/etc/p2p/node-b.pem";   // this node's cert (chain allowed)
c.client_key_path  = "/etc/p2p/node-b.key";   // 0600, from your secrets store
c.crl_path         = "/etc/p2p/ca.crl";       // optional; enforced when set
c.expected_peer_id = "node-a";                // or "" and authorize peer_identity()
c.trust_domain     = "p2p.example.org";       // optional; the peer's SPIFFE ID must be in it

p2pgpu::MtlsListener l;
if (auto s = l.listen(c, "10.0.0.5", 7443); !s.ok()) { /* fail closed */ }
auto conn = l.accept(5000);
```
Two-stage inference over mTLS (tail side; the head mirrors it with `MtlsTransport::connect`):
```cpp
auto conn = l.accept(5000);                                   // certificate already verified
p2pgpu::Channel ch(std::move(conn.value()), session_id, p2pgpu::stage_max_payload(limits));
p2pgpu::StageServerConfig sc;                                  // policy, verifier, identity, compute...
sc.allow_plaintext_dev_only = false;                          // never needed with mTLS
auto st = p2pgpu::StageServer(sc).serve_session(ch);          // refuses a head whose peer id != plan stage 0
```
Certificate requirements: P-256 or RSA >= 3072 keys, SHA-256 or stronger signatures, exactly one URI SAN `spiffe://<trust-domain>/peer/<node id>`, and an `IP:` SAN for every address peers dial. `connect()` accepts IPv4 literals only, so DNS SANs are never matched. Use EKU `serverAuth,clientAuth`. The CN may hold anything; it is a label only.

An OpenSSL extension file for a node certificate (placeholders in angle brackets):
```text
basicConstraints=critical,CA:FALSE
keyUsage=critical,digitalSignature
extendedKeyUsage=serverAuth,clientAuth
subjectAltName=IP:<node IPv4>,URI:spiffe://<trust-domain>/peer/<node id>
```
```sh
openssl x509 -req -in node-b.csr -CA ca.pem -CAkey ca.key -set_serial 0x$(openssl rand -hex 16) \
  -days 30 -sha256 -extfile node-b.ext -out node-b.pem
openssl x509 -in node-b.pem -noout -ext subjectAltName   # shows the IP and the spiffe:// URI
```

## 5. Dependencies
| Name | Version | Purpose | CVE status |
|---|---|---|---|
| OpenSSL (libssl, libcrypto) | distro package, >= 3.0 (Ubuntu 24.04: 3.0.x) | TLS 1.3, X.509, CRL | Supplied by the OS. Track distro security advisories (USN/RHSA). Not pinned by this project. Checked 2026-11-02: no live CVE lookup was performed for this change. |

## 6. Limitations and known risks
* POSIX only. Windows/MinGW builds skip mTLS.
* IPv4 literals only, with no IPv6 or DNS names yet.
* CRL is read once at `listen()`/`connect()`, so a refreshed CRL needs a new listener. No OCSP.
* Peer ids that contain `:` cannot be carried in a SPIFFE ID, so nodes that run stages need ids of `[A-Za-z0-9._-]` only (the stage binaries refuse such a `--peer-id`). Plans may still use `:` for other ids.
* The trust domain is not checked unless it is configured (`trust_domain`, `--trust-domain`). Without it, any SPIFFE ID the pinned CA issued is accepted, which is right when that CA serves one network only.
* Certificates issued before 2026-11-08 with the node id in the CN only are refused. Reissue them with the URI SAN.
* The tail side ships as `p2p_stage_worker` and the head side as `p2p_stage_head` (root `docs/commands/p2p-stage-worker.md` and `p2p-stage-head.md`), with no plaintext mode.
* Not FIPS-validated on its own. Use a FIPS provider or RHEL FIPS mode for FIPS 140-3 deployments.

## 7. Troubleshooting
| Error | Cause and fix |
|---|---|
| `listener requires verify_peer and ca_cert_path` | Set both. The listener never runs without client authentication. |
| `check_crl requires crl_path` | Provide the CRL file or set `check_crl=false`. |
| `TLS handshake failed: ... certificate verify failed` | The peer certificate does not chain to `ca_cert_path`, has expired, is revoked, or its SAN lacks the dialed IP. |
| `peer identity mismatch: expected X, got Y` | The certificate's SPIFFE peer id differs from `expected_peer_id`. |
| `peer certificate identity: no URI SAN ...` | The certificate has no `URI:spiffe://<trust-domain>/peer/<id>` SAN, for example one issued with the id in the CN only. Reissue it. |
| `peer certificate identity: more than one URI SAN` | Remove the extra URI; an X.509-SVID carries exactly one. |
| `peer certificate identity: SPIFFE trust domain is not the configured one` | The peer's certificate is in another trust domain than `trust_domain` / `--trust-domain`. Check both sides use the same domain. |
| `peer certificate identity: SPIFFE ID path is not /peer/<id>` or `SPIFFE peer id must match ...` | The URI is a SPIFFE ID with another path (for example a SPIRE workload path). Register the node as `/peer/<node id>`. |
| `trust_domain must match [a-z0-9._-]{1,255}` | The configured trust domain has uppercase or other characters; SPIFFE trust domains are lowercase. |
| `accept timed out` (Truncated) | No client within `timeout_ms`. Retry in your accept loop. |
| `SSL_read timed out` (Truncated) | The peer sent nothing before the deadline. |
| `SSL_write timed out` (Truncated) | The peer stopped reading. The transport is closed; reconnect. Raise `send_timeout_ms` only for very slow links. |
| `transport peer identity does not match plan` (NotAssigned) | The peer's SPIFFE peer id is not the plan's peer id for that stage. Issue the node a certificate whose URI SAN is `spiffe://<trust-domain>/peer/<node id>`. |
