"""CLI entry point for the Node Manager.

Usage:
    python -m p2pmanager --config node.json [--listen 127.0.0.1:8095] [--status ADDR] [--no-browser]
                         [--tray] [--start-node] [--node-exe PATH | --no-node-control]
    python -m p2pmanager run-node --config node.json [node options]   # runs the bundled Python node

Starts the loopback dashboard server, prints a one-time sign-in link and (unless ``--no-browser``) opens it in the
default browser. With ``--tray`` it shows a tray icon and runs until Quit; otherwise until Ctrl+C. ``run-node`` lets
a single packaged executable (the Windows installer build) also be the node program.

Security: the sign-in link is printed only to the caller's own terminal and is single-use for 2 minutes (see
server.py). Both addresses must be loopback (CWE-668, CWE-918). The node command is fixed here, at launch, and
cannot be changed from the browser (CWE-78). Exit codes follow the node CLI: 0 ok, 2 bad usage or configuration,
1 runtime failure.
"""
import argparse
import logging
import os
import sys
import webbrowser

from . import VERSION, supervisor, tray
from .server import Manager

PKG_PARENT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def _run_node(argv):
    """Run the bundled Python node (``p2pnode``) in this process and return its exit code."""
    from p2pnode.__main__ import main as node_main
    return node_main(argv)


def _parser():
    ap = argparse.ArgumentParser(prog="p2pmanager", description="P2P-AI Node Manager (local dashboard and tray)")
    ap.add_argument("--config", help="node.json to show and edit (created on first save if missing)")
    ap.add_argument("--listen", default="127.0.0.1:8095", help="loopback host:port to serve on (0 = any free port)")
    ap.add_argument("--status", default=None, help="node status address; default: status_listen from the config")
    ap.add_argument("--no-browser", action="store_true", help="print the sign-in link but do not open a browser")
    ap.add_argument("--tray", action="store_true", help="show a system tray icon (needs pystray and Pillow)")
    ap.add_argument("--start-node", action="store_true", help="start the node right away")
    g = ap.add_mutually_exclusive_group()
    g.add_argument("--node-exe", default=None,
                   help="absolute path of a node program of another language (default: the bundled Python node)")
    g.add_argument("--no-node-control", action="store_true",
                   help="view only: no start/stop (use when the node runs as a service or in Docker)")
    ap.add_argument("--version", action="store_true")
    return ap


def main(argv=None):
    """Parse arguments, start the server (and tray), and block until stopped. Returns the process exit code."""
    argv = list(sys.argv[1:] if argv is None else argv)
    if argv[:1] == ["run-node"]:
        return _run_node(argv[1:])
    try:
        a = _parser().parse_args(argv)
    except SystemExit as e:
        return 2 if e.code else 0
    if a.version:
        print("p2pmanager " + VERSION)
        return 0
    if not a.config:
        print("error: --config is required", file=sys.stderr)
        return 2
    if a.start_node and a.no_node_control:
        print("error: --start-node cannot be used with --no-node-control", file=sys.stderr)
        return 2
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s %(message)s")
    config_path = os.path.abspath(a.config)

    node = None
    if not a.no_node_control:
        try:
            if a.node_exe:
                node = supervisor.NodeProcess(supervisor.custom_node_argv(a.node_exe, config_path),
                                              os.path.dirname(config_path))
            else:
                env = {}
                if not getattr(sys, "frozen", False):
                    # Make the bundled p2pnode importable for `python -m p2pnode` from the config's folder.
                    env["PYTHONPATH"] = os.pathsep.join(p for p in (PKG_PARENT, os.environ.get("PYTHONPATH")) if p)
                node = supervisor.NodeProcess(supervisor.default_node_argv(config_path),
                                              os.path.dirname(config_path), env)
        except ValueError as e:
            print("error:", e, file=sys.stderr)
            return 2

    try:
        mgr = Manager(config_path, a.listen, a.status, node=node)
    except ValueError as e:
        print("error:", e, file=sys.stderr)
        return 2
    except OSError:
        print("error: cannot listen on " + a.listen + " (is another manager already running?)", file=sys.stderr)
        return 1

    if node is not None and a.start_node:
        node.start()

    use_tray = a.tray and tray.available()
    if a.tray and not use_tray:
        print("note: tray icon unavailable (install requirements-gui.txt); running without it", file=sys.stderr)

    print("Dashboard: " + mgr.origin)
    if use_tray:
        mgr.start()
        t = tray.Tray(mgr, node)
        if not a.no_browser:
            t.open_dashboard()
        t.run()  # blocks until Quit; Quit stops the node and the server
        return 0

    url = mgr.login_url()
    print("Sign-in link (single use, valid 2 minutes): " + url)
    if not a.no_browser:
        webbrowser.open(url)
    try:
        mgr.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        if node is not None and node.state()["running"]:
            node.stop()
        mgr.httpd.server_close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
