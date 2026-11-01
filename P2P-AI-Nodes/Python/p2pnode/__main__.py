"""CLI entry point: python -m p2pnode --config node.json [--once] [--print-capabilities] [--version]"""
import argparse
import json
import logging
import signal
import sys

from .config import VERSION, ConfigError, load


def main(argv=None):
    ap = argparse.ArgumentParser(prog="p2pnode", description="P2P-AI node daemon (Python)")
    ap.add_argument("--config")
    ap.add_argument("--once", action="store_true")
    ap.add_argument("--print-capabilities", action="store_true")
    ap.add_argument("--version", action="store_true")
    try:
        a = ap.parse_args(argv)
    except SystemExit as e:
        return 2 if e.code else 0
    if a.version:
        print("p2pnode-python " + VERSION)
        return 0
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    try:
        cfg = load(a.config)
    except ConfigError as e:
        print("config error:", e, file=sys.stderr)
        return 2
    from .node import Node
    node = Node(cfg)
    if a.print_capabilities:
        print(json.dumps(node.capabilities(), indent=1))
        return 0
    signal.signal(signal.SIGINT, lambda *_: node.shutdown())
    if hasattr(signal, "SIGTERM"):
        signal.signal(signal.SIGTERM, lambda *_: node.shutdown())
    return node.run(once=a.once)


if __name__ == "__main__":
    sys.exit(main())
