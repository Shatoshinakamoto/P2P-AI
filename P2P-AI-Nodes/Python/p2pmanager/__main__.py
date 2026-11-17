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
import logging.handlers
import os
import signal
import sys
import threading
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
    ap.add_argument("--log-file", default=None,
                    help="write the manager's log here (rotated, 5 x 1 MiB); default: stderr, or "
                         "<config folder>/logs/manager.log when there is no console (installed build)")
    ap.add_argument("--version", action="store_true")
    return ap


def _setup_logging(log_file, config_path):
    """Send the manager's log (the audit trail of sign-ins, refusals, start/stop and config changes) somewhere.

    Security: the audit events must not be lost just because the packaged app has no console (NIST AU-9, AU-12),
    so a windowed build logs to a rotating file next to the config, in a folder created owner-only. Rotation caps the
    disk space used (CWE-400). Log text never contains tokens or setting values (see server.py).
    """
    fmt = logging.Formatter("%(asctime)s %(levelname)s %(name)s %(message)s")
    if log_file is None and sys.stderr is None:
        log_file = os.path.join(os.path.dirname(config_path), "logs", "manager.log")
    if log_file:
        os.makedirs(os.path.dirname(os.path.abspath(log_file)), mode=0o700, exist_ok=True)
        handler = logging.handlers.RotatingFileHandler(log_file, maxBytes=1024 * 1024, backupCount=5,
                                                       encoding="utf-8")
    else:
        handler = logging.StreamHandler()
    handler.setFormatter(fmt)
    root = logging.getLogger()
    root.handlers[:] = [handler]
    root.setLevel(logging.INFO)


def _notify_no_console(text):
    """Show ``text`` in a message box when there is no console to print to (the installed, windowed build)."""
    if sys.stderr is None and os.name == "nt":
        import ctypes
        ctypes.windll.user32.MessageBoxW(None, text, "P2P-AI Node", 0x40)  # MB_ICONINFORMATION


def _on_terminate(action):
    """Run ``action`` on SIGTERM (POSIX) or SIGBREAK (Windows console) so a stop request never orphans the node."""
    for name in ("SIGTERM", "SIGBREAK"):
        sig = getattr(signal, name, None)
        if sig is not None:
            try:
                signal.signal(sig, lambda *_: action())
            except (ValueError, OSError):  # not on the main thread, or not supported here
                pass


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
    config_path = os.path.abspath(a.config)
    try:
        _setup_logging(a.log_file, config_path)
    except OSError:
        print("error: cannot open the log file", file=sys.stderr)
        return 2
    # Deprecation (ADR-025, 2026-11-17): the P2P-AI desktop app replaces this tray app. Logged once at start so the
    # notice is in the log the user sends with a support question; it changes no behaviour.
    logging.getLogger("p2pmanager").warning(
        "the Node Manager is deprecated (ADR-025) and will be removed in a later release; use the P2P-AI desktop app")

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
        msg = "cannot listen on " + a.listen + " (is another manager already running?)"
        print("error: " + msg, file=sys.stderr)
        _notify_no_console("P2P-AI Node is probably already running. Use its tray icon to open the dashboard.\n\n"
                           "(" + msg + ")")
        return 1

    if node is not None and a.start_node:
        node.start()

    use_tray = a.tray and tray.available()
    if a.tray and not use_tray:
        print("note: tray icon unavailable (install requirements-gui.txt); running without it", file=sys.stderr)

    print("Dashboard: " + mgr.origin, flush=True)
    if use_tray:
        mgr.start()
        t = tray.Tray(mgr, node)
        # A polite stop request (service manager, logoff) quits like the tray's Quit, so the node is stopped too.
        _on_terminate(lambda: t.quit())
        if not a.no_browser:
            t.open_dashboard()
        t.run()  # blocks until Quit; Quit stops the node and the server
        return 0

    url = mgr.login_url()
    print("Sign-in link (single use, valid 2 minutes): " + url, flush=True)
    if not a.no_browser:
        webbrowser.open(url)
    # shutdown() must run on another thread than serve_forever(); the finally block below then stops the node.
    _on_terminate(lambda: threading.Thread(target=mgr.httpd.shutdown, daemon=True).start())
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
