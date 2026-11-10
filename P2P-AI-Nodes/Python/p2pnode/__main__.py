"""CLI entry point: python -m p2pnode --config node.json [--once] [--print-capabilities] [--version]"""
import argparse
import json
import logging
import os
import signal
import sys
import time

from .config import VERSION, ConfigError, load


def main(argv=None):
    ap = argparse.ArgumentParser(prog="p2pnode", description="P2P-AI node daemon (Python)")
    ap.add_argument("--config")
    ap.add_argument("--once", action="store_true")
    ap.add_argument("--print-capabilities", action="store_true")
    ap.add_argument("--version", action="store_true")
    ap.add_argument("--discover", action="store_true", help="list gateways found through the discovery directories, ranked by latency, and exit (needs discovery=suggest)")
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
    if a.discover:
        # Suggest mode only: list, never connect (docs/features/node-discovery.md).
        if cfg["discovery"] not in ("suggest", "auto"):
            print('discovery is off: set "discovery": "suggest" and "discovery_directories" in the config', file=sys.stderr)
            return 2
        from . import discovery
        ranked, rejected = discovery.discover(cfg)
        print(json.dumps({"gateways": ranked, "rejected": rejected}, indent=1))
        return 0
    if cfg["discovery"] == "auto":
        # Retry with backoff (5 s doubling to 5 min) until a verified open gateway qualifies; chosen once per start.
        from . import discovery
        wait = 5.0
        while True:
            try:
                cfg, pick = discovery.resolve_auto(cfg)
                logging.info("discovery auto: gateway %s (%.0f ms)", pick["gateway_id"], pick["median_ms"])
                break
            except discovery.AutoError as e:
                logging.warning("discovery auto: %s; retrying in %.0f s", e, wait)
                time.sleep(wait)
                wait = min(wait * 2, 300.0)
    from .keyfile import KeyFileError
    from .node import Node
    try:
        node = Node(cfg)
    except KeyFileError as e:
        # An unsafe or malformed identity key file stops the node like a bad config (exit 2, the C++ node's rule).
        print("config error:", e, file=sys.stderr)
        return 2
    if a.print_capabilities:
        print(json.dumps(node.capabilities(), indent=1))
        return 0
    # NODE-SPEC 11: SIGINT and SIGTERM (Windows: Ctrl+C, and Ctrl+Break as SIGBREAK) start a graceful shutdown.
    # The handler only sets an event, so it is safe whatever the main thread is doing.
    for name in ("SIGINT", "SIGTERM", "SIGBREAK"):
        if hasattr(signal, name):
            signal.signal(getattr(signal, name), lambda *_: node.shutdown())
    code = node.run(once=a.once)
    if not node.drained:
        # Jobs still blocked in Ollama after the grace period: exit now instead of joining their threads, so shutdown
        # stays bounded (NODE-SPEC 11 step 3). Their connections close with the process.
        logging.shutdown()
        sys.stdout.flush()
        os._exit(code)
    return code


if __name__ == "__main__":
    sys.exit(main())
