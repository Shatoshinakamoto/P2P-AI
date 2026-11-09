# Nodes: signed command envelopes, parsed the same way in every node (NODE-SPEC 3.1)

## 1. Overview

A gateway sends every command to a node as a `SignedEnvelope`:
`{payload_b64, signature_hex, gateway_id, issued_at_unix, expires_at_unix, nonce_hex}`, plus an optional `command_id`.
The node checks it before it runs anything. The order is: well-formed fields, trusted gateway, TTL (at most 300 s),
not from the future (30 s skew), not expired, Ed25519 signature, nonce not replayed, then local policy.

The five nodes (Python, TypeScript, Go, Rust, C++) are meant to answer every envelope the same way. A Docker test with
a rogue gateway found that they didn't. A review of the five verifiers then found two security gaps:

| Gap | Nodes | Effect |
|---|---|---|
| **Replay through re-cased hex.** The replay cache was keyed on the `nonce_hex` text as received. Hex is case-insensitive and the signature covers the nonce bytes, so the same signed envelope with `A1B2…` in place of `a1b2…` passed again. | Go, TypeScript, Rust, C++ (Python keyed on bytes) | Within the envelope's lifetime (at most 300 s), anyone who can put a captured envelope into the gateway's answer could have the node run the command again, once for each spelling of the nonce (CWE-294). |
| **TTL difference overflow.** `expires - issued` was computed on unauthenticated values before the signature check. | Go, C++ (wrap), Rust (panic in a debug build, wrap in a release build) | A forged envelope with `issued_at_unix = -2^63` made a debug Rust node panic. In Go and C++ the wrapped difference passed the TTL check, so only the signature check stopped it. In C++ the overflow is undefined behaviour (CWE-190). |

There were also differences in the error codes, which matter for operators and for the gateway's handling:

- Go read a missing field as `""` or `0`, so a missing `signature_hex` became `bad_signature` and a missing
  `gateway_id` became `untrusted_gateway`. Go also matched keys case-insensitively and accepted CR/LF inside base64.
- Python and TypeScript turned `"1000"` or `true` into a time. Python also turned `1000.5` into 1000. TypeScript turned
  `null` into 0.
- Python accepted spaces inside hex. TypeScript accepted base64 without padding. Python, TypeScript and C++ accepted
  base64 with non-zero padding bits. C++ wrapped a time above 2^63 - 1 into a negative number.

## 2. How it works

NODE-SPEC 3.1 now lists the parsing rules, and the shared vector key `envelope_cases` in `spec/vectors.json` has 42
cases. Each case starts from one validly signed base envelope (its nonce has hex letters), sets or removes fields, and
says which code a fresh verifier must return. Three cases first verify one envelope and then a re-spelled copy, and
must get `replay`.

```mermaid
flowchart LR
  A[heartbeat answer] --> B{all six fields present,<br/>right types, strict hex,<br/>canonical base64?}
  B -- no --> X1[invalid_argument]
  B -- yes --> C{gateway_id trusted?}
  C -- no --> X2[untrusted_gateway]
  C -- yes --> D{"expires > issued and<br/>(u64) expires - issued <= 300"}
  D -- no --> X3[ttl_too_long]
  D -- yes --> E[from_future / expired] --> F{Ed25519 signature}
  F -- bad --> X4[bad_signature]
  F -- ok --> G{decoded nonce in cache?}
  G -- yes --> X5[replay]
  G -- no --> H[policy, then the command]
```

The rules:

- **Required fields:** all six, under exactly these keys. A missing or `null` field is `invalid_argument`.
  `command_id` is optional and only labels the result.
- **Types:** the four text fields are strings. The two times are JSON integers in the signed 64-bit range.
- **Encodings:** hex has an even length and only `0-9a-fA-F`. `payload_b64` is canonical standard base64: `=` padding,
  zero padding bits, no whitespace.
- **Wrong but well formed:** an empty `signature_hex` or a nonce shorter than 8 bytes is `bad_signature`, not
  `invalid_argument`.
- **TTL:** `expires <= issued` is `ttl_too_long`. Otherwise the difference is taken as an unsigned 64-bit value. That is
  exact, because the true difference is then between 1 and 2^64 - 1.
- **Replay cache:** keyed on the decoded nonce bytes (Python) or their lower-case hex (the other four).

Where each node does it:

| Node | File | Notes |
|---|---|---|
| Python | `p2pnode/crypto.py` | `_is_i64` (excludes `bool`), `_hex` (strict regex, then `bytes.fromhex`), canonical base64 re-encode check |
| TypeScript | `src/crypto.ts` | `isI64`, `isB64` (length multiple of 4), canonical re-encode check, cache key `nonce.toString("hex")` |
| Go | `internal/node/crypto.go` | `Envelope.UnmarshalJSON` (exact keys, records missing or null fields), CR/LF refused, `uint64` TTL difference, cache key `hex.EncodeToString(nonce)` |
| Rust | `src/crypto.rs` | `wrapping_sub` on `u64`, cache key `hex::encode(&nonce)` |
| C++ | `src/crypto.cpp` | unsigned values above `INT64_MAX` refused, canonical re-encode check, unsigned TTL difference, cache key `hex_encode(nonce)` |

The Go node also labels the refusal of an envelope that fails to decode with its `command_id` when that is a string,
as the Python node does. Before, it sent an empty `command_id`.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| A captured envelope is replayed under another spelling of its nonce | The replay cache keys on the decoded nonce | CWE-294; NIST SP 800-53 SC-23, IA-2(8) |
| An unauthenticated envelope overflows the TTL arithmetic, panics the node or skips the TTL check | The difference is computed without signed overflow; the times must fit in a signed 64-bit integer | CWE-190 |
| A malformed envelope is half-parsed into zero values, or nodes disagree on what is valid | Strict, shared field rules; one test vector set for all five nodes | CWE-20, CWE-1287; ASVS V5.1 |
| The error code points the operator at the wrong cause | Each failure has its own code, in the same order in every node | fail closed; NIST SI-10 |

Nothing changes for a valid envelope. Every case that was refused before is still refused, some of them with a more
precise code. Following these references does not by itself make the project compliant; that needs a formal
assessment.

## 4. How to use it

Nothing to configure. Gateways already send lower-case hex, canonical base64 and integer times, so they need no change.
To check a node build against the shared cases:

```sh
cd P2P-AI-Nodes/Python && python -m pytest tests/test_unit.py -k envelope_cases
cd P2P-AI-Nodes/TypeScript && npm test                      # "envelope case: ..." tests
cd P2P-AI-Nodes/Go && go test ./internal/node -run 'TestEnvelope|TestMalformedEnvelope'
cd P2P-AI-Nodes/Rust && cargo test --test unit envelope_cases
# C++: the envelope_cases test in p2pnode_tests
```

To add a case, add it to the `envelope_cases` block in `spec/gen_vectors.py` and patch the same entry into
`spec/vectors.json` by hand. Don't regenerate the file, because the gzip bytes of other keys change between Python
versions.

## 5. Dependencies

None added or changed. Each node uses the hex, base64, JSON and Ed25519 code it already had.

## 6. Limitations and known risks

- **TypeScript can't tell `1000.0` from `1000`.** `JSON.parse` returns the same number, so TypeScript accepts a time
  written as `1000.0` or `1e3` that the other nodes refuse. The value is the same integer and the signature covers it,
  so this only changes the error code. That case is not in the vectors.
- **TypeScript can't tell 2^63 - 1 from 2^63.** Doubles can't, so its range bound is `|x| <= 2^63`.
- **The replay cache is in memory and bounded (4096 nonces).** After a restart, or once the cache is full, an
  envelope that has not expired could be accepted again. The 300 s TTL limits that window.
- **The fix doesn't help against a gateway that signs bad envelopes.** The signature check trusts the gateway key.

## 7. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| A result with `error.code = "unauthenticated"`, `message = "invalid_argument"` | The gateway sent an envelope with a missing, `null` or mistyped field, or non-canonical base64 | Fix the gateway's envelope encoder; the vectors show each rule |
| `message = "replay"` for a command that was sent once | The gateway reused a nonce, or something resent the envelope | Use a fresh 16-byte random nonce for every envelope |
| `message = "ttl_too_long"` | `expires_at_unix - issued_at_unix` is above 300 s, or `expires <= issued` | Use a lifetime of at most 300 s |
