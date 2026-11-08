# Protocol v0.2 (wire-compatible with v0.1 framing)

All integers big-endian. Reference implementations: C++ (`runtime/include/p2pgpu/framing.hpp`, `control_plane.hpp`) and Python (`tools/interop_test.py`). Canonical example frames: `protocol/examples/frames.txt` (`type session seq payload_hex frame_hex`). A gateway-signed `ExecutionPlan` (`P2PGPU-PLAN-V1`, canonical bytes, signature and `encode_plan` form, signed with a public test-only seed): `protocol/examples/plan-v1.txt`, produced by the Go gateway's tests and checked by `test_runtime`.

## 1. Frame (32-byte header + payload)

`magic u32 0x50325047 | version u16 | type u16 | session_id u64 | sequence u64 | payload_len u32 | crc32 u32` (CRC32/zlib of payload). Decoders accept versions `kMinProtocolVersion..kProtocolVersion` (currently 1..1), reject unknown types, `payload_len > max` before allocation, CRC mismatch, and length mismatch. **Framing errors are fatal: close the connection, no resync.** CRC is not security; authenticity comes from mTLS.

| Type | Name | Type | Name |
|---|---|---|---|
| 1 | Activation | 7 | Register |
| 2 | Cancel | 8 | RegisterAck |
| 3 | Ack | 9 | Heartbeat |
| 4 | Error | 10 | Checkpoint |
| 5 | Hello | 11 | TokenEvent |
| 6 | Challenge | 12 | Metrics |

(Types 1–4 as in v0.1.)

## 2. Handshake (control channel, session_id 0)

```
Node → Coord: HELLO     min_ver u16 | max_ver u16 | node_id str | pubkey[32] | comp_mask u8 | tier u8 | vram u64 | cpu_threads u32 | nonce[32]
Coord → Node: CHALLENGE selected_ver u16 | compression u8 | server_nonce[32]
Node → Coord: REGISTER  policy(32 B) | signature[64]
Coord → Node: REGISTER_ACK accepted u8 | heartbeat_ms u32 | peer_session u64
```
`str` = u32 length + bytes (node_id `[A-Za-z0-9._-]{1,64}`). Compression mask bits: 1 none, 2 zstd, 4 lz4.

**Version negotiation:** highest version in both ranges; none ⇒ `UnsupportedVersion` and close (no downgrade below either side's minimum).
**Compression negotiation:** common bits; preference zstd > lz4 > none.
**Signature:** Ed25519 over `"p2pgpu/register/v1" | hello.nonce | server_nonce | selected_ver u16 | compression u8 | str node_id | pubkey | policy bytes`. The coordinator verifies against the **pinned** key for `node_id` (the key inside HELLO is not trusted by itself). A fresh server nonce per handshake prevents replay; any policy edit invalidates the signature.

## 3. Resource policy (32 bytes)

`max_vram u64 | max_ram u64 | max_context_tokens u32 | max_concurrent_sessions u32 (1..4096) | max_bandwidth_kbps u32 (0=unlimited) | max_cpu_percent u8 (1..100) | max_gpu_percent u8 (1..100) | allowed_compression u8 (must include none; no unknown bits) | allow_files u8 (0/1)`.

## 4. Compression envelope

`[algo tag u8: 0 none,1 zstd,2 lz4][body]`. zstd frames must declare content size; lz4 body starts with u32 original size. Decoders enforce `max_decompressed_bytes` (default 64 MiB) **before** allocating (bomb defence). Adaptive choice: skip if < `min_compress_bytes`, sampled entropy > 7.5 bits/byte, or link ≥ 10 Gbps; lz4 for fast links/low RTT, zstd otherwise.

## 5. Checkpoint (failed-session recovery)

`"P2KP" | session u64 | layer_begin u32 | layer_end u32 | next_in_seq u64 | next_out_seq u64 | completed_frames u64 | SHA-256(body)[32]`. Recovery: new runner `resume(assignment, checkpoint)` re-loads the stage and restores sequence counters; upstream resends from `next_in_seq`; sequence 0..next_in_seq−1 are rejected as replays. A checkpoint guards against corruption only — store it in a trusted location.

## 6. Errors
Stable `ErrorCode` taxonomy (`result.hpp`); details never contain secrets.
