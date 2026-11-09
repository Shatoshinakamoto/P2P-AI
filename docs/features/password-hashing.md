# Web app: password hashing (Argon2id evaluation and migration)

## Overview
The web app stores user passwords only as slow, salted hashes. Until 2026-11-08 it used scrypt with
N = 2^15, r = 8, p = 1. The roadmap asked for a written evaluation of Argon2id against that. This page is the
evaluation, and the change that followed: **new hashes use Argon2id**, old hashes keep working and are
upgraded on the user's next successful sign-in.

## Evaluation (2026-11-08)

| | scrypt N=2^15, r=8, p=1 (before) | Argon2id m=19 MiB, t=2, p=1 (now) | PBKDF2-HMAC-SHA256 600 000 (FIPS option) |
|---|---|---|---|
| OWASP Password Storage Cheat Sheet | **Below** the minimum (N=2^17, r=8, p=1, or an equivalent such as N=2^15, r=8, p=3) | Exactly the listed minimum (first choice) | Listed for FIPS-140 contexts |
| Memory-hard | yes (32 MiB) | yes (19 MiB), and resistant to side channels and GPU/ASIC trade-offs (RFC 9106) | no |
| FIPS 140-3 approved | no | no | yes (NIST SP 800-132) |
| Available without a dependency | Node `crypto.scryptSync` | Node `crypto.argon2Sync` (Node >= 24.7; the image runs Node 26.13) | Node `crypto.pbkdf2Sync` |
| Measured time per hash, Node 26.13 in the web image | ~80 ms (N=2^15, p=1) | ~41 ms | not measured |

Decision:
1. **Argon2id is the default** for new hashes, with the OWASP minimum parameters. This is faster per login than
   the old scrypt setting while being the stronger recommendation.
2. **scrypt is the fallback** when the runtime has no `argon2Sync` (Node 22 in local development and in
   `scripts/test-all`). It now uses N = 2^15, r = 8, **p = 3**, the OWASP-listed equivalent of its minimum.
3. **PBKDF2-HMAC-SHA256 with 600 000 iterations** for FIPS deployments (`PASSWORD_HASH=pbkdf2`), because
   neither Argon2 nor scrypt is FIPS-approved. The CLAUDE.md standard allows PBKDF2 in FIPS contexts.

## How it works
`P2P-AI-Web/TypeScript/src/lib/crypto.ts`:
* `hashPassword` writes a self-describing string:
  `argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>`, `scrypt$32768,8,3$<salt>$<hash>`,
  `pbkdf2-sha256$600000$<salt>$<hash>`. The original format `scrypt$32768$<salt>$<hash>` (r=8, p=1) still verifies.
* `verifyPassword` reads the scheme and parameters from the stored string and compares in constant time.
* `needsRehash` is true for another scheme than the configured one or weaker parameters.
* `POST /api/auth/login` rehashes right after a correct password (before the MFA step), audited as
  `password_rehashed`.

## How it is secure
| Threat | Control | Reference |
|---|---|---|
| Offline cracking of a leaked database | Memory-hard Argon2id at OWASP minimum, 16-byte CSPRNG salt per hash | CWE-916, CWE-759, ASVS V2.4.1/V2.4.4, NIST SP 800-63B §5.1.1.2 |
| Weak legacy hashes staying forever | Transparent rehash on successful login | ASVS V2.4 |
| Tampered stored parameters (DoS or downgrade) | Allow-listed ranges: scrypt at most 128 MiB (`128*N*r`), N a power of two from 2^14; Argon2 m 8-256 MiB, t 1-10, p 1-8; PBKDF2 100 000-10 000 000 iterations. Anything else fails verification | CWE-400, CWE-916 |
| Timing comparison | `timingSafeEqual` | CWE-208 |
| Account enumeration by timing | Unknown emails are verified against a dummy hash of the current scheme | CWE-208 |

## How to use it
Nothing to do. Optional: `PASSWORD_HASH=argon2id|scrypt|pbkdf2` (see [configuration/web-env.md](../configuration/web-env.md)).
Changing it makes new hashes and upgrades existing ones at each user's next sign-in.

## Dependencies
None (Node `crypto`). `crypto.argon2Sync` was added in Node 24.7.0. Its stability level in the Node 26 docs
was not checked (nodejs.org blocked the docs fetch on 2026-11-08). It printed no experimental warning on
Node 26.13.0 in the web image.

## Limitations and known risks
* Users who never sign in again keep their old scrypt (p=1) hash. An admin cannot force a rehash without the
  password; a password reset flow (not built yet) would cover it.
* While old and new hashes coexist, a sign-in attempt for an account with an old scrypt hash takes about 80 ms,
  against about 41 ms for unknown emails. That timing could tell an attacker the account exists. The gap closes as users sign in.
* No pepper (server-side secret mixed into the hash). `TODO(security)`: consider HMAC-peppering with a key from
  the secrets manager (ASVS V2.4.5).

## Troubleshooting
| Symptom | Fix |
|---|---|
| Logins slow on Node 22 | Expected with the scrypt fallback (p=3); use Node 26 as in the image. |
| `password_rehashed` on every login | `PASSWORD_HASH` differs between restarts or replicas; set one value. |
