# TCP Data Channel — Worker-to-Worker Activation Transfer

## Overview

The TCP data channel provides the direct worker-to-worker byte stream used for
activation frame delivery in distributed pipeline execution. Per **ADR-001** and
**ADR-008**, the gateway is control-plane only and never relays tensor/activation
payloads; activations move directly between workers over this channel.

This is the first concrete network transport for Project A's data plane. It is
designed so a real authenticated encrypted transport (mTLS/AEAD) can be swapped
in through the `Transport` interface without changing the channel logic — the
same fail-closed pattern used by `DenyAllVerifier` for signatures.

## Components

| File | Purpose |
|---|---|
| `runtime/include/p2pgpu/tcp_channel.hpp` | `Transport` interface, `PlainTcpTransport`, `CreditWindow`, `Channel` declarations |
| `runtime/src/tcp_channel.cpp` | POSIX socket implementation of `PlainTcpTransport` + `Channel` send/recv with credit backpressure |
| `runtime/tests/test_runtime.cpp` | `MockTransport`, `test_credit_window`, `test_channel_send_round_trip`, `test_channel_recv_round_trip` |

## Architecture

```
Worker A                                    Worker B
+-----------+                             +-----------+
| StageRunner | --encode_frame()---->  +----| Channel  |<--decode_frame()--| StageRunner |
|           |   send_frame()         |     +-----------+     recv_frame() |           |
+-----------+                        |            ^                      +-----------+
                                     |            | credit grant
                                     v            |
                             +-----------+        |
                             | Channel   |--------+
                             +-----------+
                                     ^
                                     |
                             +-----------+
                             | Transport | (mTLS/AEAD swap-in)
                             +-----------+
```

1. **Transport** (abstract): `connect()`, `accept()`, `send()`, `recv()`, `close()`,
   `is_encrypted()`. The channel does not know which transport it rides.
2. **PlainTcpTransport**: POSIX TCP socket, unencrypted. Labeled **INSECURE — DEV
   ONLY**. Replace with mTLS/AEAD before untrusted network use.
3. **CreditWindow**: bounds in-flight bytes per channel. Receiver grants credits;
   sender consumes credits before each write. Prevents resource exhaustion (CWE-400).
4. **Channel**: wraps a Transport with credit-based flow control. Encodes frames
   via `framing.hpp` (32-byte header + CRC32 + sequence), sends on credit,
   receives and decodes frames, grants credits back after delivery.

## How it works

### Send path
1. Caller invokes `send_frame(type, sequence, payload)`.
2. `Channel` encodes the frame (magic `P2PG`, version, session_id, sequence,
   payload_len, CRC32).
3. `Channel` checks `CreditWindow.consume(frame_size)`. If insufficient credits,
   returns `ResourceExhausted` — no socket write occurs.
4. `Transport.send()` writes the full frame. On failure, credits are refunded.

### Recv path
1. `Channel.recv_frame()` fills an internal read buffer from `Transport.recv()`.
2. Scans the buffer for a complete frame (header + payload).
3. Validates magic, version, payload size cap via `framing::decode_frame()`.
4. On valid frame: compacts buffer, grants credits back for payload length,
   returns the `Frame`.
5. On corrupt/magic-mismatch frame: drops one byte and resyncs (does not trust
   the stream).

### Flow control
- Initial window: 16 MiB (configurable).
- Credits are consumed on send, granted on successful recv decode.
- If credits are exhausted, `send_frame` returns `ResourceExhausted` rather
  than blocking unboundedly.
- The receiver grants credits only after decoding a frame, providing backpressure.

## How it is secure

- **CWE-400 / resource exhaustion:** Bounded read/write buffers, credit-based
  backpressure, max payload cap (256 MiB default from `kDefaultMaxPayload`).
  `Transport::send()` and `Channel::send_frame()` take `send_timeout_ms` (default
  `kDefaultSendTimeoutMs` = 10 s): one deadline for the whole buffer. A peer that
  stops reading gets the transport closed with `Truncated` instead of blocking the
  sender forever. `PlainTcpTransport` writes with `MSG_DONTWAIT` (non-blocking per
  call on Windows) after `poll()`, and uses `MSG_NOSIGNAL` so a vanished peer
  gives EPIPE, not a process-killing SIGPIPE (CWE-248).
- **CWE-119 / buffer overflow:** All socket reads/writes are bounds-checked.
  No stack buffers sized from peer input. Frame payload length validated before
  any allocation (delegated to `framing::decode_frame`).
- **CWE-319 / plaintext exposure:** `PlainTcpTransport` is unencrypted and
  unauthenticated. `is_encrypted()` returns `false`. Labeled
  **SECURITY-WARNING: INSECURE — DEV ONLY**. The production transport is
  `MtlsTransport` (see mtls-transport.md), a `Transport` subclass.
- **CWE-287 / peer identity:** `Transport::peer_identity()` returns the
  authenticated peer (the peer id from the mTLS certificate's SPIFFE ID; empty for plaintext), exposed as
  `Channel::transport_peer_identity()`. Protocols may authorize on it only when
  `transport_encrypted()` is true; the stage protocol binds it to the plan.
- **CWE-294 / replay:** Sequence numbers are enforced by `framing::SequenceGuard`
  (strictly monotonic per session; replays and gaps rejected).
- **CWE-362 / race conditions:** Single-threaded event loop per channel; no
  shared mutable state between threads.
- **CWE-209 / secret leakage:** Error `detail` strings never contain keys,
  peer IDs, or prompts. `remote_address()` is for logging/audit only, never
  used for authorization.
- **ADR-001 / ADR-008:** Gateway is not in the data path. Activations move
  directly worker-to-worker; the channel has no knowledge of the gateway.

## Limitations and known risks

- `PlainTcpTransport` provides **no encryption, no authentication, no integrity
  protection** beyond CRC32 (accidental corruption only). Do not use on
  untrusted networks.
- No reconnection logic: if the connection drops, the channel is closed and
  must be re-established by the caller (session fails safely per ADR-007).
- No read deadlines enforced on blocking sockets (POSIX `recv` blocks until
  data or error). A production implementation should use `poll`/`select` with
  timeouts.
- Frame resync drops one byte at a time on corruption; a sustained attack
  could cause byte-by-byte scanning. Consider a framed resync protocol for
  high-threat environments.
- No TLS certificate validation, no peer identity binding at the transport
  layer. These are handled by the control plane (enrollment, signed plans)
  but the transport itself is not yet authenticated.

## Troubleshooting

| Symptom | Likely cause | Fix |
|---|---|---|
| `ResourceExhausted` on `send_frame` | Credits exhausted; receiver hasn't granted more | Receiver calls `grant_credits()` after processing frames |
| `BadMagic` / `UnsupportedVersion` | Peer running different protocol version | Ensure both ends use protocol v0.1 (version = 1) |
| `PayloadTooLarge` | Frame payload exceeds 256 MiB cap | Reduce activation size or increase `max_payload` |
| Connection refused | Peer not listening / wrong address | Verify peer address and port; check firewall |
| `Transport not encrypted` | Using PlainTcpTransport on untrusted network | Replace with mTLS/AEAD `Transport` implementation |

## Verification status

- `test_credit_window`: consume/grant/cap/exhaust behavior (unit test).
- `test_channel_send_round_trip`: frame encode → mock transport → field checks.
- `test_channel_recv_round_trip`: frame queue → decode → activation round-trip.
- Not yet compiled (no g++ on authoring machine). Run `make test` when g++ is available.
