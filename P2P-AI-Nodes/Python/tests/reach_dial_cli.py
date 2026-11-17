"""TEST ONLY: the Python node's dialer as a stand-alone forwarder, for the two-NAT Docker test
(scripts/punch_nat_e2e.py --scenario python-cone | python-symmetric, deploy/compose.punch-python.yml).

It runs exactly the code the node runs for ``reach`` in node.json (reach.RelayForwarder with reach_quic.PunchDialer),
with the same allow-lists, but listens on a fixed loopback port so the test can fetch through it like through
``p2preach dial``. Log lines have the Go agent's shape and no address (CWE-532).

Usage: python -I reach_dial_cli.py --relay URL --to <id>.reach.p2p-ai.invalid:PORT --listen-port N --ca FILE
       [--allow-private-relay] [--no-punch]
"""
import argparse
import json
import logging
import os
import signal
import sys
import threading

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
from p2pnode import reach  # noqa: E402


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--relay", required=True)
    ap.add_argument("--to", required=True)
    ap.add_argument("--listen-port", type=int, default=18090)
    ap.add_argument("--ca", default="")
    ap.add_argument("--allow-private-relay", action="store_true")
    ap.add_argument("--no-punch", action="store_true")
    a = ap.parse_args()
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(message)s", stream=sys.stderr)
    url = "https://" + a.to
    # SECURITY: the same validation as node.json (reach.validate), so the test cannot use looser rules.
    block = reach.validate({"relays": [a.relay], "ca_file": a.ca, "allow_private_relay": a.allow_private_relay,
                            "punch": not a.no_punch}, url)
    fwd = reach.RelayForwarder.from_config(url, block)
    fwd.start(a.listen_port)
    stop = threading.Event()
    signal.signal(signal.SIGTERM, lambda *_: stop.set())
    signal.signal(signal.SIGINT, lambda *_: stop.set())
    stop.wait()
    fwd.stop()
    print(json.dumps(fwd.stats), file=sys.stderr)


if __name__ == "__main__":
    main()
