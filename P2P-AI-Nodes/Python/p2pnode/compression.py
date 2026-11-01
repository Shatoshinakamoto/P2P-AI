"""gzip compression with a hard decompression cap (NODE-SPEC section 6). SECURITY: CWE-409 bomb defence."""
import base64
import binascii
import gzip
import hashlib
import zlib


class CompressionError(ValueError):
    pass


def compress_b64(data):
    return base64.b64encode(gzip.compress(data, mtime=0)).decode()


def decompress_b64(b64, limit):
    try:
        raw = base64.b64decode(b64, validate=True)
    except (binascii.Error, ValueError, TypeError) as e:
        raise CompressionError("bad base64") from e
    d = zlib.decompressobj(16 + zlib.MAX_WBITS)
    try:
        out = d.decompress(raw, limit + 1)  # SECURITY: never inflate beyond limit+1
    except zlib.error as e:
        raise CompressionError("bad gzip") from e
    if len(out) > limit or d.unconsumed_tail:
        raise CompressionError("decompressed size exceeds limit")
    return out


def sha256_hex(data):
    return hashlib.sha256(data).hexdigest()
