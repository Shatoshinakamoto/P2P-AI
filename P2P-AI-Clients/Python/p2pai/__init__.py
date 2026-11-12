"""p2pai: the Python client of a P2P AI gateway (docs/features/client-sdk-python.md).

Re-exports the client and its errors; see client.py for the security controls.
"""
from .client import MAX_SSE_LINE, VERSION, APIError, Client, InvalidIdError, clean

__all__ = ["APIError", "Client", "InvalidIdError", "MAX_SSE_LINE", "VERSION", "clean"]
