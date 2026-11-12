# Data-Plane Protocol v0.1 (worker <-> worker)

Status: DRAFT, implemented in `runtime/include/p2pgpu/`. Control-plane messages (registration,
capabilities, jobs) live in the shared folder `protocol/control/` (moved from `p2p-ai-model-network/protocol/` on 2026-11-12).

## 1. Versioning
`version` is a u16 in every frame header. v0.1 == `1`. A receiver rejects any other value
(`UnsupportedVersion`). Negotiation (HELLO) is a TODO; until then both ends must run the same version.

## 2. Frame (32-byte header, big-endian)
| Offset | Size | Field | Notes |
|---|---|---|---|
| 0 | 4 | magic | `0x50325047` ("P2PG") |
| 4 | 2 | version | `1` |
| 6 | 2 | type | 1 Activation, 2 Cancel, 3 Ack, 4 Error; others rejected |
| 8 | 8 | session_id | must equal the session authorized by the signed plan |
| 16 | 8 | sequence | starts at 0, strictly +1 per frame per session |
| 24 | 4 | payload_len | rejected if > receiver cap (default 256 MiB) BEFORE allocation |
| 28 | 4 | crc32 | CRC-32 of payload; accidental-corruption check only |

## 3. Activation payload
`dtype u8 | rank u8 | dims u32[rank] | raw bytes`. dtype: 1 F32, 2 F16, 3 BF16, 4 I8. Rank 1..8, all dims > 0,
total bytes <= 4 GiB, declared size must equal actual size. Tensor bytes are little-endian (v0.1 hosts only).

## 4. Integrity and replay rules
- Sequence: first frame is 0; lower = `SequenceReplay`, higher = `SequenceGap`; session aborts on either.
- CRC32 is NOT a security control. Authenticity and confidentiality MUST be provided by an authenticated
  encrypted channel (mTLS/AEAD) -- **not yet implemented** (see TODO).

## 5. ExecutionPlan
Fields: plan_id, session_id, model{name, digest(sha256 hex), layer_count}, stages[{index, peer_id,
device_index, layer_begin(incl), layer_end(excl)}], gateway_id, issued_at, expires_at, nonce[16], signature.
Signed bytes = `canonical_bytes()` (domain tag `P2PGPU-PLAN-V1`, length-prefixed, big-endian, signature excluded).
Stages must tile `[0, layer_count)` with no gap or overlap.

Worker authorization order (all must pass): structure -> trusted gateway -> TTL <= policy -> not from the future
(skew) -> not expired -> signature -> digest in allowlist -> this peer is assigned -> device exists -> not replayed.

## 6. Session state machine
`Created -> Authorized -> Loading -> Ready -> Running -> Completed`. `Cancelled`/`Failed` reachable from any
non-terminal state. Terminal states accept nothing. A Cancel frame releases the backend and ends the session.

## 7. Cancellation and failure
Cancel frame (type 2) is sequence-checked like any other. Any decode/backend error moves the stage to `Failed`
and releases the backend (ADR-007: abort + reschedule).

## 8. Error taxonomy
BadMagic, UnsupportedVersion, UnknownMessageType, PayloadTooLarge, Truncated, ChecksumMismatch, SequenceReplay,
SequenceGap, InvalidPlan, PlanExpired, PlanTtlTooLong, PlanReplay, UntrustedSigner, BadSignature,
ModelNotAllowed, NotAssigned, DeviceInvalid, InsufficientCapacity, LatencyTooHigh, InvalidTransition,
InvalidArgument, Overflow, ResourceExhausted. Append-only.

## 9. Not yet specified
HELLO/CHALLENGE and version negotiation, PeerIdentity/certificates, flow control/credits, token-event schema,
resource-policy schema, real signature algorithm (planned Ed25519 via a vetted library).
