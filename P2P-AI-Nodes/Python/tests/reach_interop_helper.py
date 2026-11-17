"""TEST ONLY helper for P2P-AI-Nodes/Go/internal/reach/pyinterop_test.go: the Python node's dialer against the real Go
relay and gateway agent (ADR-026 phase 2b).

Usage (the Go test runs it): python -I reach_interop_helper.py RELAY_ADDR RELAY_NAME CA_FILE GATEWAY_ID PORT

Steps: one connection through the relay (which starts the background punch), wait up to 10 s for the QUIC path, then
three connections that must go over QUIC, each echoing a payload of several QUIC packets. The gateway's target is an
echo server. Prints one JSON line with the result and counts, never an address (CWE-532). allow_loopback stands in
for two NATs, as in the Go tests; it is never reachable from a config file.
"""
import json
import logging
import os
import socket
import sys
import time

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
from p2pnode import reach, reach_quic  # noqa: E402


def echo(addr, text):
    """Send ``text`` through the local forwarder and return what came back."""
    with socket.create_connection(addr, timeout=10) as s:
        s.sendall(text)
        got = b""
        while len(got) < len(text):
            b = s.recv(65536)
            if not b:
                break
            got += b
    return got


def main():
    relay_addr, relay_name, ca, gid, port = sys.argv[1:6]
    host, _, rport = relay_addr.rpartition(":")
    logging.basicConfig(level=logging.INFO, format="%(message)s", stream=sys.stdout)
    relay = (host, int(rport), relay_name)  # TEST ONLY: loopback address with the certificate's name
    ctx = reach.relay_context(ca)
    punch = reach_quic.PunchDialer(gid, [relay], ctx, allow_loopback=True)
    fwd = reach.RelayForwarder(gid, int(port), [relay], ctx, punch=punch)
    addr = fwd.start()
    res = {"result": "fail"}
    try:
        first = b"first, through the relay"
        res["relay_echo"] = echo(addr, first) == first
        res["path_after_first"] = punch.path
        deadline = time.monotonic() + 10
        while punch.path != "quic" and time.monotonic() < deadline:
            time.sleep(0.05)
        res["path"] = punch.path
        big = b"direct " * 2000  # several QUIC packets each way
        res["quic_echoes"] = sum(echo(addr, big) == big for _ in range(3))
        time.sleep(0.3)
        res["stats"] = fwd.stats
        if res["relay_echo"] and res["path"] == "quic" and res["quic_echoes"] == 3:
            res["result"] = "pass"
    finally:
        fwd.stop()
    print(json.dumps(res, sort_keys=True))
    return 0 if res["result"] == "pass" else 1


if __name__ == "__main__":
    sys.exit(main())
