# Node security model

| Threat | Control | Reference |
|---|---|---|
| Rogue gateway issuing commands | Pinned gateway id + Ed25519 public key; envelopes verified (TTL ≤300 s, 30 s skew, nonce replay cache 4096) | CWE-345, CWE-294, NIST SC-8/IA-3 |
| Impersonating the node | Ed25519 identity, challenge-response auth over both nonces | NIST IA-5 |
| Unsafe operations | Closed op set, default deny, allowlist of model digests | CWE-862, ASVS V4 |
| Resource exhaustion | 2-model cap, concurrency, rate limit, GPU/CPU/temp ceilings | CWE-400, NIST SC-5 |
| Zip/prompt bombs | Capped inflate, prompt size cap, strict base64, sha256 check | CWE-409 |
| Backdoored pulled model | `allow_pull` off; digest must equal signed digest | CWE-494 |
| Auto-load abused to fetch or run new models | `auto_load` off by default; loads only an allowed, already-installed model; never pulls; one load at a time | NIST CM-7, CWE-400 |
| Info leakage | Errors are generic (`inference backend error`) | CWE-209 |
| Exposed admin surface | Status server loopback-only | CWE-668 |
| Transport | TLS (Python/TS/Go incl. CA, mTLS, pinning; Rust https only; C++ none, sidecar required) | NIST SC-13/SC-23 |

Identity keys are hex seed files (`*.key`, git-ignored). Every node creates them owner-only (0600) on POSIX. The C++ node also checks the file on load: it must be a regular file, a group/other-accessible file owned by the node's user is tightened to 0600 with a warning, and one owned by another user is refused. On Windows the C++ node creates it with a protected owner-only ACL and tightens or refuses an unsafe one; the other nodes rely on the directory ACL there. Crypto uses vetted libraries only (stdlib/ring-class libs, Monocypher in C++). These controls are not a compliance claim; formal assessment is required.
