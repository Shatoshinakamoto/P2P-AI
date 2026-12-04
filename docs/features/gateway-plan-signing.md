# Gateway-signed execution plans (Go gateway)

## 1. Overview
The C++ runtime in `P2P-AI-Distributed/CPP` can split one model across several machines: a head node runs the first layers and a stage worker (`p2p_stage_worker`) runs the rest. A worker serves a session only when it carries an **execution plan** signed by a gateway it trusts. The plan names the model by its SHA-256 digest, the peer, device and layer range of every stage, a session id, a validity window and a nonce.

Until 2026-11-08 nothing could produce such a plan outside the C++ tests, which blocked the head-side driver (REQUIREMENTS R-007, R-050). The Go gateway can now sign plans:

* `POST /v1/admin/plans` signs a plan for the stages an admin gives it and returns the exact bytes a head sends to its workers.
* `GET /v1/admin/plans/key` returns the public key and a ready trust-file line for the workers.
* The plan key is a separate Ed25519 key (`GATEWAY_PLAN_KEY_FILE`), never the node-command key.

It is off unless `GATEWAY_PLAN_KEY_FILE` is set. The head node runs a plan with [`p2p_stage_head`](../commands/p2p-stage-head.md). What is still missing: the gateway choosing stages and starting the head itself when it routes to the distributed tier (section 6).

## 2. How it works
```mermaid
sequenceDiagram
  participant A as Admin (API port)
  participant G as Go gateway
  participant H as Head node (p2p_stage_head)
  participant W as Stage worker (C++)
  A->>G: GET /v1/admin/plans/key
  G-->>A: gateway_id, public_key_hex, trust_line
  Note over W: trust file + --trusted-gateway gateway_id
  A->>G: POST /v1/admin/plans {model, stages, ttl_s}
  Note over G: validate, random plan id / session id / nonce, sign, self-verify
  G-->>A: plan (JSON view), plan_b64, plan_sha256
  A->>H: plan_b64
  H->>W: Open frame carrying the plan (mTLS)
  Note over W: decode_plan, authorize_plan: signer, TTL, digest, own stage, device, replay ledger
```
* Code: `P2P-AI-Gateways/Go/internal/gateway/plan_sign.go` (encoding, validation, signer, handler), routes in `server.go`, the setting in `config.go`, the shared key loader `loadOrCreateSeedKey` in `node_attach.go`.
* **Encoding.** `canonicalBytes` is byte for byte the C++ `canonical_bytes()` ("P2PGPU-PLAN-V1"): big-endian integers, u32-length-prefixed strings, in this order: tag, plan id, session id, model name, model digest, layer count, gateway id, issued, expires, 16 nonce bytes, stage count, then per stage index, peer id, device, first layer, end layer. The signature covers these bytes. The wire form (`plan_b64`) is the canonical bytes, a u32 signature length (64) and the signature, the same as C++ `encode_plan()`; `plan_sha256` is the C++ `plan_hash()`.
* **What the gateway fills in.** The plan id, session id (random, non-zero 64-bit), nonce (16 random bytes), issue time (now) and expiry (now + `ttl_s`), the gateway id (`GATEWAY_ID`), and each stage's index (its position in the list).
* **Checks before signing** (the C++ `validate_structure` plus stricter ones):

| Field | Rule |
|---|---|
| `model.name` | 1-256 characters of `A-Z a-z 0-9 . _ : / @ + -`. A label only; workers authorize by digest. |
| `model.digest` | 64 hex characters (SHA-256 of the GGUF file); signed in lower case. |
| `model.layer_count` | 1-4096. |
| `stages` | 2-64 stages. Each `peer_id` matches `[A-Za-z0-9._:-]{1,128}` (the worker's `--peer-id`) and is used once. `device_index` 0-1023. Layers tile `[0, layer_count)` in order: the first stage starts at 0, each next stage starts where the last ended, the last ends at `layer_count`. |
| `ttl_s` | 30-3600 seconds, default 600. Workers refuse plans that live longer than their `max_plan_ttl_s` (3600). |
| anything else | Unknown fields (including `index`, `plan_id`, `gateway_id`), wrong types, negative or fractional numbers are refused with 400. |

* **Self-check.** After signing, the gateway verifies its own signature and validates the plan again; if either fails it answers 500 and hands out nothing.
* **Shared test vector.** `P2P-AI-Distributed/CPP/protocol/examples/plan-v1.txt` holds one fixed plan signed with a public test seed. The Go test `TestPlanVector` rebuilds it and must match the file byte for byte (and a pinned hash). The C++ `test_runtime` decodes it with `decode_plan`, verifies it with the real `Ed25519Verifier`, authorizes it with `authorize_plan` for both stages, and checks that every single-bit change of the encoded plan (2,248 for the 281-byte vector) is refused.

### Endpoints (API port, admin key)
| Method and path | Body | Answer |
|---|---|---|
| `GET /v1/admin/plans/key` | none | `{gateway_id, public_key_hex, trust_line, version, max_ttl_s, default_ttl_s}`. `trust_line` is `<gateway_id> <public_key_hex>`, ready for a worker's trust file. |
| `POST /v1/admin/plans` | `{model:{name, digest, layer_count}, stages:[{peer_id, device_index, layer_begin, layer_end}], ttl_s?}` | 200 `{plan:{version, plan_id, session_id, gateway_id, model, stages, issued_at_s, expires_at_s, nonce_hex, signature_hex}, plan_b64, plan_sha256, gateway_id, gateway_public_key_hex}`. `plan_id` and `session_id` are decimal strings (they do not fit a JavaScript number). |

Errors: 401/403 without a valid admin key; 400 with the reason for a bad plan; 404 "plan signing is off" when `GATEWAY_PLAN_KEY_FILE` is not set; 500 "plan could not be signed" if the random source or the self-check fails.

## 3. How it is secure
| Threat | Control | Reference |
|---|---|---|
| A plan is changed after signing (other peers, layers, model) | Ed25519 over one length-prefixed, domain-separated encoding of every field; workers verify it against the pinned key and accept only canonical encodings | CWE-345, CWE-347, NIST SC-13 |
| Go and C++ disagree about what was signed | Shared vector checked by both test suites, plus a pinned hash in the Go test; an independent Python re-encoding was also run (section 4.5) | CWE-347, NIST SSDF PW.7 |
| A plan is used twice | Fresh random plan id, session id and nonce per plan; short lifetime; workers keep a replay ledger | CWE-294 |
| One key signs two kinds of message | Plan key separate from the node-command key, by path (config check) and by value (start-up check) | NIST SP 800-57 Part 1 section 5.2 |
| The plan key leaks | Owner-only file, created with `O_EXCL` and mode 0600 from `crypto/rand`; opened and then checked on the open handle (regular file, at most 256 bytes, no group or other access); never logged or returned | CWE-321, CWE-732, CWE-367, CWE-59 |
| Anyone signs plans | Admin key required on both endpoints; 404 when off | CWE-306, NIST AC-3, AC-6 |
| A malformed request yields a plan workers read differently | Allow-lists on every field, unique peers, contiguous tiling, strict JSON (unknown fields refused), and the self-check | CWE-20, ASVS V5.1 |
| Log injection or missing audit trail | Each signed plan is logged (`msg=plan signed`) with request id, admin key id, plan id, session id, model, digest, peers and expiry; all values are allow-listed first | NIST AU-2, AU-12, CWE-117, CWE-532 |
| Error details leak | Internal failures answer a plain 500 | CWE-209 |

Ed25519 is approved in FIPS 186-5. In Go's FIPS 140-3 mode (`GODEBUG=fips140=on`) it comes from the Go Cryptographic Module; check that module's current CMVP certificate status before relying on it for a FIPS requirement. Following these controls does not make a deployment compliant with any standard by itself; that needs an assessment.

## 4. How to use it
1. Turn it on. In the root `docker-compose.yml` the setting passes through from `.env`:
   ```
   GATEWAY_PLAN_KEY_FILE=/data/gateway-plan.key    # on the gateway-only gateway_data volume
   ```
   Natively, point it at any owner-only path, not the node key file. The gateway logs `plan signing on (gateway_id=... plan_public_key_hex=...)` at start.
2. Get the key for the workers:
   ```bash
   curl -s -H "Authorization: Bearer $GATEWAY_ADMIN_KEY" https://gateway.example.org/v1/admin/plans/key
   ```
   Add `trust_line` to each worker's trust file (with a comment naming the gateway, who asked and the date, see [stage-worker-files.md](../files/stage-worker-files.md#trust-file)) and start the worker with `--trusted-gateway <gateway_id>`.
3. Sign a plan for a two-stage model (the head `node-a` runs layers 0-11, the worker `node-b` runs 12-23 on its first GPU):
   ```bash
   curl -s -H "Authorization: Bearer $GATEWAY_ADMIN_KEY" -H 'Content-Type: application/json' \
     -d '{"model":{"name":"qwen2.5:0.5b","digest":"<sha256sum of the GGUF>","layer_count":24},
          "stages":[{"peer_id":"node-a","device_index":0,"layer_begin":0,"layer_end":12},
                    {"peer_id":"node-b","device_index":0,"layer_begin":12,"layer_end":24}],
          "ttl_s":600}' \
     https://gateway.example.org/v1/admin/plans
   ```
   Each `peer_id` must be the worker's `--peer-id` (and the `<id>` of the SPIFFE ID `spiffe://<trust-domain>/peer/<id>` in its TLS certificate, so `[A-Za-z0-9._-]` only for stage nodes). The digest must be the worker's `--model-sha256`.
4. Save `plan_b64` to a file on the head node (`jq -r .plan_b64`) and run [`p2p_stage_head`](../commands/p2p-stage-head.md) with it. A plan can be used once and only until `expires_at_s`.
5. Check compatibility yourself: `go test ./internal/gateway -run TestPlan` (in `P2P-AI-Gateways/Go`) and `ctest --test-dir build -R runtime_unit` (in `P2P-AI-Distributed/CPP`). On 2026-11-08 the vector was also re-encoded from its fields by an independent Python script and its signature verified with the `cryptography` package, and a plan signed by the real gateway binary was decoded, verified and authorized by `test_runtime` (point `P2PGPU_PLAN_VECTOR` at a file in the vector's format to check your own plan). In Docker (Windows 11 / Docker Desktop, `15c7d60`) the gateway image created the key file with mode 600, signed a valid plan, refused a plan with a layer gap (400) and a request without the admin key (401), and wrote only valid JSON log lines without the admin key.

## 5. Dependencies
Go standard library only (`crypto/ed25519`, `crypto/rand`, `crypto/sha256`, `encoding/binary`, `encoding/json`). No new third-party package. The C++ side uses the libsodium already pinned in its CMake build (1.0.20). `govulncheck` was not run in this session.

## 6. Limitations and known risks
* **Not in the live path yet.** An operator signs a plan and runs `p2p_stage_head`; chat requests to the "distributed" tier still go to Ollama-backed nodes. The next step is letting the gateway choose stages from attached, approved nodes and start the head (MASTER-TODO section 10).
* **Peers are what the admin says.** The gateway does not check that the named peers exist, are approved, or have the device and memory for their layers. A wrong plan fails at the worker (`NotAssigned`, `DeviceInvalid`) or is slow; it cannot make a worker run another model or another layer range than the plan says.
* **One key per gateway, no rotation endpoint.** To rotate, stop the gateway, replace the file, start it, and update every worker's trust file. Plans signed with the old key then fail with `BadSignature`. Revoking a single plan before it expires is not possible; keep `ttl_s` short.
* **Per replica.** Each gateway replica has its own key file unless they share it. Workers can trust several gateway ids.
* **Plans are public.** Anyone who sees a plan learns the peer ids and layer layout. It does not let them use it: the worker also requires the head's mTLS certificate and its signed messages.
* **Key in a file, not an HSM.** The runtime's threat model asks for plan-signing keys to be kept offline or in an HSM. Here the key is an owner-only file on the gateway's volume, so anyone with root on the gateway host or access to that volume can sign plans. KMS or HSM signing is a to-do; until then keep the volume gateway-only and encrypted at rest.
* On Windows (native gateway) the file mode check is skipped; protect the key file with an ACL.

## 6a. The plan journal (leases across a restart)

`GATEWAY_PLAN_JOURNAL_FILE` (optional) turns on the gateway-side half of the
worker's plan ledger. Every plan the gateway signs is appended to it as one JSON
line (the gateway's plan id, session id, model name and digest, the peer ids,
issue and expiry times, and the nonce hex — no key material), and the write is
fsynced **before** the plan is returned, so the plan is never "issued" to a head
unless its record is durable. At start the gateway re-loads the file, so it still
knows which leases are live after a crash: `Live(now)` returns the entries whose
expiry is later than now. A corrupt or malformed journal stops the start (fail
closed, `NIST AU-12`), and the file is refused if it is a symlink (`CWE-59`,
`CWE-22`) and created `0600` when missing (`CWE-377`). A journal is only
accepted together with a plan key (`GATEWAY_PLAN_JOURNAL_FILE` without
`GATEWAY_PLAN_KEY_FILE` is refused at config). The remaining gap is the scheduler
using the journal to re-place a peer whose lease expired and to choose stages from
approved peers at the request's trust level (MASTER-TODO section 10).

## 7. Troubleshooting
| Symptom | Cause and fix |
|---|---|
| `404 plan signing is off` | `GATEWAY_PLAN_KEY_FILE` is not set on this gateway. |
| Gateway exits: `GATEWAY_PLAN_JOURNAL_FILE needs GATEWAY_PLAN_KEY_FILE` | The journal records signed plans; it needs the plan key too. Set both, or drop the journal. |
| Gateway exits: `plan journal: read ...` | The journal file is corrupt or unreadable. Inspect it; a bad line stops the start on purpose. |
| Gateway exits: `GATEWAY_PLAN_KEY_FILE must differ from GATEWAY_NODE_KEY_FILE` | Use a separate file. |
| Gateway exits: `... must hold a different key from GATEWAY_NODE_KEY_FILE` | The two files hold the same seed (for example a copy). Delete the plan key file and let the gateway create a new one. |
| Gateway exits: `plan key file must not be readable by group or others (chmod 600)` | `chmod 600` the file (owner: the gateway user, UID 10001 in the images). |
| Gateway exits: `GATEWAY_ID must match [A-Za-z0-9._:-]{1,128} ...` | Workers could not pin that id; pick one with only those characters. |
| `400 stages[1].layer_begin must be 12 ...` | Stages must cover the layers in order without gaps or overlap. |
| `400 invalid plan request ...` | An unknown field (do not send `index`, `plan_id` or `gateway_id`), a negative or fractional number, or a wrong type. |
| Worker logs `UntrustedSigner` | Its `--trusted-gateway` or trust file does not name this `gateway_id`. |
| Worker logs `BadSignature` | Its trust file has another key for this gateway id (old key, other replica). Compare with `GET /v1/admin/plans/key`. |
| Worker logs `PlanExpired`, `PlanTtlTooLong` or `PlanReplay` | The plan is too old, longer than 3600 s, or was used already. Sign a new one. |
| Worker logs `ModelNotAllowed` | `model.digest` is not the worker's `--model-sha256`. |
