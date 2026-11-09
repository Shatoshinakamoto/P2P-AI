# Feature: Framing, integrity, replay guard (`framing.hpp`, `activation.hpp`)
1. **Overview** -- Safe parsing of untrusted worker-to-worker bytes. Spec: `protocol/protocol-v0.1.md`.
2. **How it works** -- 32-byte header, payload cap checked first, CRC32, per-session strictly sequential `SequenceGuard`.
3. **How it is secure** -- length validated before allocation (CWE-130/770), overflow-checked tensor sizes (CWE-190), replay/gap rejection (CWE-294), bounded session table. CRC32 is NOT authentication -- the encrypted channel must supply that.
4. **How to use** -- `encode_frame`/`decode_frame`; one `SequenceGuard` per receiving peer (or per `StageRunner`).
5. **Dependencies** -- none.
6. **Limitations** -- no transport yet; little-endian tensor bytes only; no flow control.
7. **Troubleshooting** -- `ChecksumMismatch`: corruption in transit; `SequenceGap`: lost frame -> session must abort (ADR-007).
