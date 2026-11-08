"""System tray icon for the Node Manager (Windows, macOS, Linux desktops).

What it does: shows a coloured dot (green = node online, amber = running but not registered, red = stopped,
grey = unknown) and a menu: Open dashboard, Start node, Stop node, Quit. "Open dashboard" makes a fresh one-time
sign-in link and hands it to the default browser, so the user never copies a link by hand.

Inputs/outputs: menu clicks from the logged-in desktop user; calls into the in-process Manager and NodeProcess.
Trust boundary: none new. The tray runs in the manager's own process and opens no port; it only calls the same
functions the dashboard uses.

Security controls:
- The sign-in link goes straight to the OS's default-browser handler (``webbrowser.open``) and is never written to
  disk or logs (CWE-532). It is single-use and expires after 2 minutes (see server.py).
- Quit stops the node this manager started, so no unsupervised node is left running after the user quits.

Dependencies (optional; only needed for the tray, the dashboard works without them):
- ``pystray`` 0.19.5 (LGPL-3.0): the de-facto cross-platform tray library for Python (Win32, macOS AppKit,
  AppIndicator/GTK and Xorg backends). Last release 2023-09, so low activity; no known advisories in PyPI's
  advisory data (pip-audit, 2026-11-08). Isolated in this module so it can be replaced without touching the rest.
- ``Pillow`` 13.0.0: draws the icon in memory (no image files are loaded, so no untrusted image parsing).
Pinned with hashes in ``requirements-gui.txt``; see docs/files/requirements-gui.md.
"""
import importlib
import logging
import threading
import webbrowser

log = logging.getLogger("p2pmanager")

COLOURS = {"online": (46, 160, 67), "warn": (210, 140, 20), "stopped": (200, 50, 40), "unknown": (130, 130, 130)}
LABELS = {"online": "online", "warn": "running, not registered", "stopped": "not running", "unknown": "checking"}


def available():
    """Return True if pystray and Pillow can be imported (the tray is optional)."""
    try:
        importlib.import_module("pystray")
        importlib.import_module("PIL.Image")
    except Exception:  # ImportError, or a backend that fails to load on a headless system
        return False
    return True


def state_of(snapshot):
    """Map a Manager.snapshot() to one of the COLOURS keys."""
    if not snapshot.get("reachable"):
        return "stopped"
    st = snapshot.get("status") or {}
    if snapshot.get("healthy") and st.get("registered") is True:
        return "online"
    return "warn"


def make_icon_image(state, size=64):
    """Draw the tray image for ``state`` in memory and return a PIL Image."""
    from PIL import Image, ImageDraw
    img = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    d.ellipse((4, 4, size - 4, size - 4), fill=(32, 38, 48, 255))
    m = size // 4
    d.ellipse((m, m, size - m, size - m), fill=COLOURS[state] + (255,))
    return img


class Tray:
    """The tray icon bound to a Manager (and optionally a NodeProcess).

    Args:
        manager (server.Manager): running dashboard server.
        node (supervisor.NodeProcess|None): process to start/stop; None hides those menu items.
        poll_s (float): how often the icon colour is refreshed.
    """

    def __init__(self, manager, node=None, poll_s=3.0):
        import pystray
        self.pystray = pystray
        self.manager = manager
        self.node = node
        self.poll_s = poll_s
        self.state = "unknown"
        self._stop = threading.Event()
        item = pystray.MenuItem
        items = [item("Open dashboard", self.open_dashboard, default=True)]
        if node is not None:
            items += [item("Start node", self.start_node, enabled=lambda _i: not self._running()),
                      item("Stop node", self.stop_node, enabled=lambda _i: self._running())]
        items += [pystray.Menu.SEPARATOR, item("Quit", self.quit)]
        self.icon = pystray.Icon("p2p-ai-node", make_icon_image("unknown"), "P2P-AI Node: checking",
                                 menu=pystray.Menu(*items))

    def _running(self):
        return bool(self.node and self.node.state()["running"])

    def open_dashboard(self, *_):
        """Open a fresh single-use sign-in link in the default browser."""
        webbrowser.open(self.manager.login_url())

    def start_node(self, *_):
        ok, msg = self.node.start()
        log.info("node start requested from the tray: %s", msg)
        self.refresh()

    def stop_node(self, *_):
        # Stopping can take up to 10 s; do it off the tray's UI thread.
        def work():
            ok, msg = self.node.stop()
            log.info("node stop requested from the tray: %s", msg)
            self.refresh()
        threading.Thread(target=work, daemon=True).start()

    def refresh(self):
        """Poll the node once and update the icon colour and tooltip."""
        try:
            state = state_of(self.manager.snapshot())
        except Exception:  # never let a polling error kill the tray
            state = "unknown"
        try:
            if state != self.state:
                self.icon.icon = make_icon_image(state)
            self.icon.title = "P2P-AI Node: " + LABELS[state]
            self.icon.update_menu()
        except Exception:
            # The desktop's tray host can disappear (Explorer restart, no tray on a Linux desktop). Keep polling;
            # the dashboard still works and the next refresh tries again.
            log.debug("tray icon update failed", exc_info=True)
        self.state = state

    def _poll(self):
        while not self._stop.wait(self.poll_s):
            self.refresh()

    def quit(self, *_):
        """Stop polling, stop the node this manager started, stop the server, remove the icon."""
        self._stop.set()
        if self._running():
            self.node.stop()
        self.manager.shutdown()
        self.icon.stop()

    def run(self):
        """Show the icon and block until Quit (must run on the main thread on macOS)."""
        def setup(icon):
            icon.visible = True
            self.refresh()
            threading.Thread(target=self._poll, name="p2pmanager-tray-poll", daemon=True).start()
        self.icon.run(setup=setup)
