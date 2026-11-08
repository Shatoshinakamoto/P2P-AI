#!/usr/bin/env python3
"""Reference implementation of the P2P GPU v1 frame format (protocol/protocol-v0.2.md).

Purpose: independent second implementation used to prove wire interoperability with the
C++ runtime. Stdlib only. Trust boundary: decode() treats input as untrusted and validates
magic, version range, type, length cap and CRC before returning (CWE-20, CWE-130).
Security note: CRC32 is integrity-against-corruption only; authenticity comes from mTLS.

Usage: python interop_test.py <path-to-interop_tool>   (also run by ctest as `interop_python`)
"""
import struct
import subprocess
import sys
import tempfile
import zlib

MAGIC = 0x50325047
MIN_VERSION, VERSION = 1, 1
MAX_PAYLOAD = 64 * 1024 * 1024
HEADER = struct.Struct(">IHHQQII")  # magic ver type session seq len crc  (32 bytes)
assert HEADER.size == 32


def encode(msg_type, session_id, seq, payload, max_payload=MAX_PAYLOAD):
    if len(payload) > max_payload:
        raise ValueError("payload too large")
    return HEADER.pack(MAGIC, VERSION, msg_type, session_id, seq, len(payload),
                       zlib.crc32(payload) & 0xFFFFFFFF) + payload


def decode(data, max_payload=MAX_PAYLOAD):
    if len(data) < HEADER.size:
        raise ValueError("truncated header")
    magic, ver, mtype, sid, seq, plen, crc = HEADER.unpack_from(data)
    if magic != MAGIC:
        raise ValueError("bad magic")
    if not MIN_VERSION <= ver <= VERSION:
        raise ValueError("unsupported version")
    if not 1 <= mtype <= 12:
        raise ValueError("unknown type")
    if plen > max_payload:
        raise ValueError("payload too large")
    if len(data) - HEADER.size != plen:
        raise ValueError("length mismatch")
    payload = data[HEADER.size:]
    if zlib.crc32(payload) & 0xFFFFFFFF != crc:
        raise ValueError("crc mismatch")
    return mtype, sid, seq, payload


def main(tool):
    out = subprocess.run([tool, "emit"], check=True, capture_output=True, text=True).stdout
    lines, mine = out.strip().splitlines(), []
    assert len(lines) == 12, "expected 12 frames"
    for line in lines:
        t, sid, seq, ph, fh = line.split()
        t, sid, seq = int(t), int(sid), int(seq)
        payload, frame = bytes.fromhex(ph), bytes.fromhex(fh)
        assert decode(frame) == (t, sid, seq, payload), "C++ frame not decoded identically"
        assert encode(t, sid, seq, payload) == frame, "Python encoding differs from C++"
        mine.append(f"{t} {sid} {seq} {ph} {encode(t, sid, seq, payload).hex()}")
    # Negative cases must be rejected by the Python decoder as well.
    good = bytes.fromhex(lines[0].split()[4])
    for bad in (b"X" + good[1:], good[:-1], good + b"\0", good[:4] + b"\x00\x09" + good[6:],
                good[:6] + b"\x00\x63" + good[8:]):
        try:
            decode(bad)
        except ValueError:
            continue
        raise AssertionError("malformed frame accepted")
    with tempfile.NamedTemporaryFile("w", suffix=".txt", delete=False) as f:
        f.write("\n".join(mine) + "\n")
    subprocess.run([tool, "check", f.name], check=True)
    print("python<->c++ interop OK (12 message types, both directions)")


if __name__ == "__main__":
    main(sys.argv[1])
