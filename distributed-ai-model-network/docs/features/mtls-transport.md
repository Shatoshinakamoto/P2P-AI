# mTLS data-plane transport (MtlsTransport + MtlsListener)

## 1. Overview
Worker-to-worker activation frames travel over TCP. `PlainTcpTransport` is plain text and DEV ONLY. `MtlsTransport` (client) and `MtlsListener` (server) carry the same frames over **TLS 1.3 with mutual certificate authentication**, so each side proves its identity with a certificate issued by the cluster CA before any frame is exchanged.

Source: `runtime/include/p2pgpu/mtls_transport.hpp`, `runtime/src/mtls_transport.cpp`. Tests: `runtime/tests/test_mtls.cpp` (ctest `mtls_loopback`, 20 cases including the send deadline, the two-stage protocol over mTLS and the `p2p_stage_worker` accept loop; shared fixtures in `runtime/tests/stage_test_rig.hpp`). Built when CMake finds OpenSSL (`P2PGPU_ENABLE_MTLS=ON`, the default) on a POSIX host.

## 2. How it works
```mermaid
sequenceDiagram
  participant A as Worker A (MtlsTransport)
  participant B as Worker B (MtlsListener)
  B->>B: listen(cfg, "0.0.0.0" or IP, port)
  A->>B: TCP connect (connect_timeout_ms)
  A->>B: TLS 1.3 ClientHello (SNI = dialed IP)
  B->>A: server cert (CN=node-b, SAN IP:...)
  A->>A: chain to CA, SAN covers dialed IP, CN == expected_peer_id
  A->>B: client cert (CN=node-a)
  B->>B: chain to CA, not revoked (CRL), CN == expected_peer_id (if set)
  A-->>B: activation frames (encrypted, both directions)
```
* **Client:** `initialize(cfg)` then `connect(ip, port, timeout)`. The handshake is bounded by the timeout. On success `peer_identity()` returns the server certificate's CN.
* **Server:** `listen(cfg, bind_ip, port)` (port 0 = ephemeral, read it back with `port()`), then `accept(timeout_ms)`. That call returns a connected `MtlsTransport` only after the client certificate verifies. Use `peer_identity()` on the result for authorization.
* After the handshake, sockets are non-blocking. `recv()` keeps one overall deadline across internal TLS records such as TLS 1.3 session tickets. `send(data, n, send_timeout_ms)` loops until every byte is written or the deadline (default 10 s) passes. On timeout the session is closed, because OpenSSL cannot abandon a partly written record.
* `peer_identity()` overrides `Transport::peer_identity()`, so protocol code can read the verified CN through `Channel::transport_peer_identity()`. The two-stage protocol (sharded-inference.md) requires it to equal the plan's peer id.

## 3. How it is secure
| Threat | Control | Reference |
|---|---|---|
| Eavesdropping or tampering on the wire | TLS 1.3 only, no downgrade | CWE-319, NIST SC-8, SC-13, SP 800-52r2 |
| Impersonating a worker | Mutual certificates, chain to a pinned CA, CN bound to `expected_peer_id` | CWE-287, CWE-295, NIST IA-3 |
| Valid certificate for a different host | SAN must cover the dialed IP (`SSL_set1_host`, no partial wildcards) | CWE-297 |
| Stolen or retired worker certificate | CRL loaded **and enforced** (`X509_V_FLAG_CRL_CHECK`). `check_crl` without `crl_path` fails closed | CWE-299 |
| Client that never sends a certificate | Server uses `SSL_VERIFY_FAIL_IF_NO_PEER_CERT`. The listener refuses to start with `verify_peer=false` | CWE-287 |
| Slowloris, a silent peer, or a peer that stops reading | Handshake bounded by `SO_RCVTIMEO`/`SO_SNDTIMEO`. `recv()` and `send()` each have one overall poll deadline | CWE-400, NIST SC-5 |
| A node with a valid certificate joining another node's session | Stage protocol binds the certificate CN to the signed plan's peer id on both sides | CWE-287, CWE-290, NIST IA-3 |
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
auto st = p2pgpu::StageServer(sc).serve_session(ch);          // refuses a head whose CN != plan stage 0
```
Certificate requirements: P-256 or RSA >= 3072 keys, SHA-256 or stronger signatures, the CN set to the node ID, and an `IP:` SAN for every address peers dial. `connect()` accepts IPv4 literals only, so DNS SANs are never matched. Use EKU `serverAuth,clientAuth`.

## 5. Dependencies
| Name | Version | Purpose | CVE status |
|---|---|---|---|
| OpenSSL (libssl, libcrypto) | distro package, >= 3.0 (Ubuntu 24.04: 3.0.x) | TLS 1.3, X.509, CRL | Supplied by the OS. Track distro security advisories (USN/RHSA). Not pinned by this project. Checked 2026-11-02: no live CVE lookup was performed for this change. |

## 6. Limitations and known risks
* POSIX only. Windows/MinGW builds skip mTLS.
* IPv4 literals only, with no IPv6 or DNS names yet.
* CRL is read once at `listen()`/`connect()`, so a refreshed CRL needs a new listener. No OCSP.
* Peer identity is the subject CN. A custom SAN or URI identity (SPIFFE-style) is future work.
* The tail side ships as `p2p_stage_worker` (see the root `docs/commands/p2p-stage-worker.md`), which serves `StageServer` behind `MtlsListener` with no plaintext mode. No head-side binary exists yet: a head constructs `MtlsTransport` and calls `StageHead` with `allow_plaintext_dev_only = false`.
* Not FIPS-validated on its own. Use a FIPS provider or RHEL FIPS mode for FIPS 140-3 deployments.

## 7. Troubleshooting
| Error | Cause and fix |
|---|---|
| `listener requires verify_peer and ca_cert_path` | Set both. The listener never runs without client authentication. |
| `check_crl requires crl_path` | Provide the CRL file or set `check_crl=false`. |
| `TLS handshake failed: ... certificate verify failed` | The peer certificate does not chain to `ca_cert_path`, has expired, is revoked, or its SAN lacks the dialed IP. |
| `peer identity mismatch: expected X, got Y` | The certificate CN differs from `expected_peer_id`. |
| `accept timed out` (Truncated) | No client within `timeout_ms`. Retry in your accept loop. |
| `SSL_read timed out` (Truncated) | The peer sent nothing before the deadline. |
| `SSL_write timed out` (Truncated) | The peer stopped reading. The transport is closed; reconnect. Raise `send_timeout_ms` only for very slow links. |
| `transport peer identity does not match plan` (NotAssigned) | The peer's certificate CN is not the plan's peer id for that stage. Issue the node a certificate whose CN equals its node id. |
