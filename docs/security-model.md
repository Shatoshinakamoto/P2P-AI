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
| Privacy of prompts on volunteer nodes | **Known risk:** nodes see their shard of data. Use trust domains (private/trusted/public); do not send sensitive prompts to public nodes. | open |

## Known vulnerabilities in current code (accepted until fixed; tracked in NEXT_TODO P0)

- `web/src/app/api/auth/route.ts`: unsigned JSON session cookie, no password verification, admin granted by email substring (CWE-287, CWE-565, CWE-639).
- `web/src/lib/auth.ts`: rate-limit and usage checks fail open (CWE-636).
- Go gateway: plain HTTP, no authentication, only a body-size cap (CWE-306, CWE-319).

## Secrets

Never commit keys; use env vars/secret stores; `.env.example` holds placeholders only. Crypto: Argon2id/bcrypt for passwords, AES-GCM/TLS 1.3 in transit, CSPRNG only.
