"""CLI entry point: ``python -m p2pmanager --config node.json [--listen 127.0.0.1:8095] [--status ADDR] [--no-browser]``.

Starts the loopback dashboard server, prints a one-time sign-in link and (unless ``--no-browser``) opens it in the
default browser. Runs until Ctrl+C.

Security: the sign-in link is printed only to the caller's own terminal and is single-use for 2 minutes (see
server.py). Both addresses must be loopback (CWE-668, CWE-918). Exit codes follow the node CLI: 0 ok, 2 bad usage or
configuration, 1 runtime failure.
"""
import argparse
import logging
import sys
import webbrowser

from . import VERSION
from .server import Manager


def main(argv=None):
    """Parse arguments, start the server, and block until interrupted. Returns the process exit code."""
    ap = argparse.ArgumentParser(prog="p2pmanager", description="P2P-AI Node Manager (local dashboard)")
    ap.add_argument("--config", required=False, help="node.json to show (also gives status_listen)")
    ap.add_argument("--listen", default="127.0.0.1:8095", help="loopback host:port to serve on (0 = any free port)")
    ap.add_argument("--status", default=None, help="node status address; default: status_listen from the config")
    ap.add_argument("--no-browser", action="store_true", help="print the sign-in link but do not open a browser")
    ap.add_argument("--version", action="store_true")
    try:
        a = ap.parse_args(argv)
    except SystemExit as e:
        return 2 if e.code else 0
    if a.version:
        print("p2pmanager " + VERSION)
        return 0
    if not a.config:
        print("error: --config is required", file=sys.stderr)
        return 2
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s %(message)s")
    try:
        mgr = Manager(a.config, a.listen, a.status)
    except ValueError as e:
        print("error:", e, file=sys.stderr)
        return 2
    except OSError:
        print("error: cannot listen on " + a.listen + " (is another manager already running?)", file=sys.stderr)
        return 1
    url = mgr.login_url()
    print("Dashboard: " + mgr.origin)
    print("Sign-in link (single use, valid 2 minutes): " + url)
    if not a.no_browser:
        webbrowser.open(url)
    try:
        mgr.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        mgr.httpd.server_close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
