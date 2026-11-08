# Security Model

Standards followed as design targets (not a compliance claim): NIST SP 800-218 SSDF, NIST SP 800-53 (AC, IA, SC, SI), OWASP ASVS L2, OWASP Top 10, CWE Top 25. Reporting: [SECURITY.md](SECURITY.md). Deeper threat model: `distributed-ai-model-network/docs/THREAT-MODEL.md`.

## Trust boundaries

1. Internet to gateway (untrusted clients). 2. Gateway to nodes (nodes are semi-trusted volunteers). 3. Node to node (activations). 4. Browser to web app.

## Controls

| Threat | Control | Status |
|---|---|---|
| Fake gateway | TLS + node-side TLS pin | spec |
| Rogue/forged plan | Ed25519-signed plans, expiry, nonce; node re-checks policy (ADR-006) | C++ verifier exists |
| Replay | nonce cache + sequence numbers | done in C++ |
| Model swap | identify by SHA-256 digest (ADR-005), node allow-list | done in Go policy |
| Arbitrary code on nodes | typed operations only, no tool execution on nodes (ADR-004) | design |
| Eavesdropping on activations | mTLS TLS 1.3 | C++ code, untested |
| Decompression bomb | size limits before inflate | done |
| Flooding / abuse | gateway-only entry, rate limits, caps, body limit | partial |
| Malicious node output | prompt/response drift check, redundant sampling (future) | partial |
| Privacy of prompts on volunteer nodes | **Known risk:** nodes see their shard of data. Trust levels (private/trusted/public) with a required level per request, so sensitive prompts never reach public nodes: designed in [public-network.md](public-network.md), not built yet. | open (design 2026-11-08) |

## Known vulnerabilities in current code

The three listed here until 2026-11-08 are fixed (checked against the code on 2026-11-08):

- Web sessions are opaque random tokens stored only as SHA-256, with a per-session CSRF token, and passwords are checked
  with scrypt (`p2p-ai-model-network/web/src/lib/auth.ts`, `crypto.ts`). Admin rights no longer come from an email
  substring.
- The web rate limiter fails closed on a bad configuration (`ratelimit.ts`).
- The Go gateway requires an API key on every inference and admin route, and serves TLS when `GATEWAY_TLS_CERT` and
  `GATEWAY_TLS_KEY` are set; plain HTTP on a non-loopback address must be turned on explicitly
  (`GATEWAY_ALLOW_INSECURE_HTTP=true`, dev only).

Open risks are tracked in [MASTER-TODO.md](MASTER-TODO.md) and [production-readiness.md](production-readiness.md). The
public-network risks (prompt privacy on volunteer nodes, bad output, fake identities) are in
[public-network.md](public-network.md), with the policies in [policies/](policies/README.md).

## Secrets

Never commit keys; use env vars/secret stores; `.env.example` holds placeholders only. Crypto: Argon2id/bcrypt for passwords, AES-GCM/TLS 1.3 in transit, CSPRNG only.
