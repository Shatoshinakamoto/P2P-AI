"""Identity, signing and signed-envelope verification (NODE-SPEC sections 2, 3, 3.1).

SECURITY: Ed25519 via `cryptography` (no custom crypto, CWE-327); verification fails closed in a fixed order;
nonce replay cache is bounded (CWE-770); gateway must be explicitly trusted (CWE-345).
"""
import base64
import collections
import hashlib
import json
import struct
import time

from cryptography.exceptions import InvalidSignature
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey, Ed25519PublicKey

from .keyfile import load_or_create_seed

AUTH_TAG = b"P2PNODE-AUTH-V1"
CMD_TAG = b"P2PNODE-CMD-V1"
MAX_TTL = 300
MAX_SKEW = 30


class EnvelopeError(Exception):
    def __init__(self, code):
        super().__init__(code)
        self.code = code


class Identity:
    def __init__(self, seed):
        self._key = Ed25519PrivateKey.from_private_bytes(seed)
        self.public_key = self._key.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
        self.peer_id = hashlib.sha256(self.public_key).hexdigest()[:40]

    def sign(self, data):
        return self._key.sign(data)

    @staticmethod
    def load_or_create(path):
        """Load the identity from ``identity_key_file``, or create a new one there.

        :raises p2pnode.keyfile.KeyFileError: on an unsafe, malformed or unreadable key file.

        SECURITY: every file check (owner-only permissions, no links, size and content) is in ``keyfile`` (NODE-SPEC
        2.1; CWE-732, CWE-59, CWE-367).
        """
        return Identity(load_or_create_seed(path))


def auth_bytes(client_nonce, server_nonce, gateway_id):
    return AUTH_TAG + client_nonce + server_nonce + gateway_id.encode()


def envelope_bytes(gateway_id, issued, expires, nonce, payload):
    g = gateway_id.encode()
    return CMD_TAG + struct.pack(">H", len(g)) + g + struct.pack(">qq", issued, expires) + \
        struct.pack(">H", len(nonce)) + nonce + payload


def verify_signature(public_key, message, signature):
    try:
        Ed25519PublicKey.from_public_bytes(public_key).verify(signature, message)
        return True
    except (InvalidSignature, ValueError):
        return False


class EnvelopeVerifier:
    def __init__(self, gateway_id, gateway_public_key, cache_size=4096):
        self.gateway_id = gateway_id
        self.pub = gateway_public_key
        self.seen = collections.OrderedDict()
        self.cache_size = cache_size

    def verify(self, env, now=None):
        """Return the decoded GatewayCommand dict or raise EnvelopeError(code)."""
        now = int(time.time()) if now is None else now
        try:
            gid = env["gateway_id"]
            issued, expires = int(env["issued_at_unix"]), int(env["expires_at_unix"])
            nonce = bytes.fromhex(env["nonce_hex"])
            sig = bytes.fromhex(env["signature_hex"])
            payload = base64.b64decode(env["payload_b64"], validate=True)
        except (KeyError, ValueError, TypeError):
            raise EnvelopeError("invalid_argument")
        if gid != self.gateway_id:
            raise EnvelopeError("untrusted_gateway")
        if expires - issued > MAX_TTL or expires <= issued:
            raise EnvelopeError("ttl_too_long")
        if issued > now + MAX_SKEW:
            raise EnvelopeError("from_future")
        if now >= expires:
            raise EnvelopeError("expired")
        if len(nonce) < 8 or not verify_signature(self.pub, envelope_bytes(gid, issued, expires, nonce, payload), sig):
            raise EnvelopeError("bad_signature")
        if nonce in self.seen:
            raise EnvelopeError("replay")
        self.seen[nonce] = True
        while len(self.seen) > self.cache_size:
            self.seen.popitem(last=False)
        try:
            cmd = json.loads(payload)
        except ValueError:
            raise EnvelopeError("invalid_argument")
        if not isinstance(cmd, dict):
            raise EnvelopeError("invalid_argument")
        return cmd
