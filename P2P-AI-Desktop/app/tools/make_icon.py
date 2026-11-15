#!/usr/bin/env python3
"""make_icon.py -- writes the desktop app's placeholder icons (src-tauri/icons/icon.ico and icon.png).

Purpose: tauri-build needs icons/icon.ico to build the Windows resource. Until a designed icon exists, this draws a
plain one (two linked dots on a blue square) so the files are reproducible from source instead of an opaque binary.
Inputs: none. Outputs: icon.ico (32x32 and 256x256 PNG entries) and icon.png (256x256) next to tauri.conf.json.
Security: standard library only (zlib, struct); writes only inside src-tauri/icons.
Run: python3 -I tools/make_icon.py
"""
import struct
import zlib
from pathlib import Path

OUT = Path(__file__).resolve().parent.parent / "src-tauri" / "icons"


def png(size: int) -> bytes:
    """Returns a size x size RGBA PNG: a blue square with two white dots joined by a line."""
    bg, fg = (37, 99, 235, 255), (255, 255, 255, 255)
    r = size // 8
    a, b = (size * 3 // 10, size * 7 // 10), (size * 7 // 10, size * 3 // 10)
    rows = []
    for y in range(size):
        row = bytearray([0])  # filter type 0
        for x in range(size):
            on = any((x - cx) ** 2 + (y - cy) ** 2 <= r * r for cx, cy in (a, b))
            # The line between the dots: points close to x + y == size.
            on = on or (abs((x + y) - size) <= max(1, size // 32) and a[0] <= x <= b[0])
            row += bytes(fg if on else bg)
        rows.append(bytes(row))
    raw = b"".join(rows)

    def chunk(kind: bytes, data: bytes) -> bytes:
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data) & 0xFFFFFFFF)

    ihdr = struct.pack(">IIBBBBB", size, size, 8, 6, 0, 0, 0)
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) + chunk(b"IDAT", zlib.compress(raw, 9)) + chunk(b"IEND", b"")


def ico(images: list) -> bytes:
    """Packs PNG images into an ICO file (Windows Vista and newer read PNG entries)."""
    head = struct.pack("<HHH", 0, 1, len(images))
    offset = 6 + 16 * len(images)
    dirs, data = b"", b""
    for size, blob in images:
        dirs += struct.pack("<BBBBHHII", size % 256, size % 256, 0, 0, 1, 32, len(blob), offset + len(data))
        data += blob
    return head + dirs + data


if __name__ == "__main__":
    OUT.mkdir(parents=True, exist_ok=True)
    big = png(256)
    (OUT / "icon.png").write_bytes(big)
    (OUT / "icon.ico").write_bytes(ico([(32, png(32)), (256, big)]))
    print("wrote", OUT / "icon.ico", "and", OUT / "icon.png")
