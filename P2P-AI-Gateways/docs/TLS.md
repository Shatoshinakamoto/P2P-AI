# Gateway TLS deployment

## Overview

All four gateway servers can terminate TLS natively. Set `GATEWAY_TLS_CERT` and `GATEWAY_TLS_KEY` to a matching
PEM certificate and private key; startup rejects partial or unreadable/mismatched pairs. Native TLS is restricted
to TLS 1.2 or newer. A reverse proxy remains supported when certificate lifecycle, routing, or centralized policy
is managed outside the gateway.

The gateway currently authenticates node registration with the shared `GATEWAY_ENROLL_TOKEN`. After enrollment,
nodes authenticate heartbeat and deregistration requests with their issued per-node bearer token. The gateway
does **not** currently request or verify client certificates (mTLS); TLS here protects transport and authenticates
the server to clients, not the peer enrollment identity.

## Bind policy and configuration

| Setting | Default | Security effect |
|---|---|---|
| `GATEWAY_TLS_CERT` | empty | PEM server certificate; required with the private key for HTTPS |
| `GATEWAY_TLS_KEY` | empty | matching PEM private key; protect it as a secret and restrict filesystem access |
| `GATEWAY_ALLOW_INSECURE_HTTP` | `false` | development-only exception allowing HTTP on a non-loopback bind; never enable for production |
| `GATEWAY_LISTEN` | `127.0.0.1:8080` | loopback permits local plaintext for development; public binds require TLS by default |

With no certificate pair, each implementation permits plaintext only on an unambiguously loopback bind
(`127.0.0.0/8`, `::1`, or `localhost`). Unknown hostnames and wildcard binds are treated as non-loopback.
`GATEWAY_ALLOW_INSECURE_HTTP=true` is an explicit development escape hatch, not a production setting.

Configure the same paths in each implementation's environment:

```powershell
$env:GATEWAY_LISTEN = "0.0.0.0:8443"
$env:GATEWAY_TLS_CERT = "C:\secure\gateway-chain.pem"
$env:GATEWAY_TLS_KEY = "C:\secure\gateway-key.pem"
$env:GATEWAY_ADMIN_KEY = "use-a-secret-manager-value-at-least-16-chars"
```

For deployments on Unix-like systems, make the key readable only by the gateway service account (for example
mode `0600`) and the certificate readable by that account. Use a certificate issued by the deployment's trusted
CA and connect with normal certificate verification, for example `curl --cacert ca.pem https://gateway.example/health  # Example production TLS URL; for local testing without TLS, use http://127.0.0.1:8080/health`.
Do not use the test fixture as a deployment certificate.

## Reverse proxy option

TLS can instead terminate at nginx, Caddy, HAProxy, or another maintained reverse proxy. Bind the gateway to
loopback or a private interface reachable only by the proxy, restrict proxy-to-gateway network access, and use
TLS on that hop when it crosses a host or otherwise untrusted network. The proxy should enforce request-header
and body-read timeouts and forward only the required client address information. Go additionally uses a 10-second
header-read timeout, 30-second request-read timeout, and 60-second idle timeout; it intentionally leaves response
write deadlines unset so streaming responses are not cut off. TypeScript uses a 10-second headers timeout and a
30-second request timeout. Rust (since 2026-11-12) closes a connection whose request headers are not complete within
10 seconds, on the plain and the TLS listener, and a TLS handshake that does not finish within 10 seconds
(`HEADER_READ_TIMEOUT`, `TLS_HANDSHAKE_TIMEOUT` in `Rust/src/server.rs`). Do not expose a plaintext
gateway listener publicly.

## Tests and dependencies

TLS negotiation and configuration validation are included in each language's test suite. The shared
`decentralized/gateway-core/tests/fixtures/tls-test-cert.pem` and `tls-test-key.pem` (moved from the retired Rust gateway, ADR-031) are self-signed test-only material; their private
key is intentionally committed solely to enable deterministic local TLS tests. Never copy them into a deployment.

The Rust gateway adds `axum-server` 0.8.0 with rustls support to serve its existing axum router over HTTPS.
The Go, Python, and TypeScript implementations use their existing TLS stacks. Check dependency advisories before
release using `govulncheck ./...`, `pip-audit -r requirements.txt`, `npm audit`, and `cargo audit` in their
respective implementation directories; scanner results are environment- and date-specific.

## Limitations and verification

No client-certificate enrollment is implemented. Enrollment remains based on the configured shared token and
per-node bearer tokens; adding mTLS would require a separately designed compatibility and certificate-lifecycle
contract. TLS encryption does not replace gateway API-key authorization, node endpoint SSRF checks, or network
segmentation. TLS 1.2+ configuration is not by itself a formal NIST or STIG compliance assessment.

Run the gateway tests from each implementation directory:

```powershell
# Go
go test -race ./...; go vet ./...
# Python
python -m unittest discover -s . -t . -p "test_*.py"
# TypeScript
npm test
# Rust
cargo fmt --check; cargo test; cargo clippy --all-targets --all-features
```
