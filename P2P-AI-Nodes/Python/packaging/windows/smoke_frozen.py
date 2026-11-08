"""End-to-end smoke test of the frozen (PyInstaller) build of the Node Manager and the Python node.

Purpose: prove that the programs build.ps1 is about to package actually work, before they are signed and shipped.
Unit tests run against the source tree; a frozen build can still fail on its own (a module PyInstaller did not
collect, a missing data file, a wrong sibling path). This script runs the frozen ``p2p-node-manager`` with
``--start-node``, lets it start the frozen ``p2pnode`` next to it, and checks over the manager's own HTTP API that:
the sign-in link works, the dashboard page and its script are served, the node registers with a mock gateway, the
node log reaches the manager, and Stop stops the node through the graceful request (SIGTERM on POSIX,
CTRL_BREAK_EVENT on Windows) rather than the manager's hard-stop fallback. The manager is then terminated and must exit.

Usage (from the build venv, which has cryptography for the mock gateway)::

    python -I smoke_frozen.py <folder with p2p-node-manager(.exe) and p2pnode(.exe)> <P2P-AI-Nodes/Python folder>

Inputs: the frozen folder (built by this build, trusted) and the source folder (for ``tests/mocks.py``). Everything
runs on 127.0.0.1 with ports chosen by the OS; nothing leaves the computer and nothing is downloaded.
Output: one line per check on stdout; exit code 0 when every check passed, 1 otherwise.

Security:
- Loopback only: the mock gateway, mock Ollama, the node's status server and the manager all bind 127.0.0.1 with an
  OS-chosen port, so no other machine can reach them during the build (NIST SC-7).
- Programs are started with an argument list, never a shell (CWE-78), by absolute path from the folder given,
  never through PATH (CWE-426).
- The config and the node identity key live in a fresh temporary folder (created owner-only by ``mkdtemp``) that is
  removed afterwards; the mock gateway's key is throwaway test material, never a real key (CWE-798).
- Every wait has a deadline and every child process is stopped in ``finally``, so a broken build fails instead of
  hanging the build machine (CWE-400).

Dependencies: Python standard library, plus ``tests/mocks.py`` (needs cryptography, pinned in requirements-build.txt).
"""
import http.client
import json
import os
import shutil
import signal
import subprocess  # nosec B404
import sys
import tempfile
import threading
import time

EXE = ".exe" if os.name == "nt" else ""
DEADLINE_S = 60.0


class _Lines:
    """Collect a child's stdout lines on a thread so reads never block the test (the pipe is drained continuously)."""

    def __init__(self, stream):
        self.lines = []
        self._cv = threading.Condition()
        threading.Thread(target=self._pump, args=(stream,), daemon=True).start()

    def _pump(self, stream):
        for line in stream:
            with self._cv:
                self.lines.append(line.rstrip("\r\n"))
                self._cv.notify_all()

    def wait_for(self, prefix, timeout):
        """Return the first line starting with ``prefix``, or None after ``timeout`` seconds."""
        end = time.monotonic() + timeout
        with self._cv:
            while True:
                for line in self.lines:
                    if line.startswith(prefix):
                        return line
                left = end - time.monotonic()
                if left <= 0:
                    return None
                self._cv.wait(left)


def main(argv):
    """Run the smoke test; return 0 if every check passed, else 1."""
    if len(argv) != 2:
        print("usage: smoke_frozen.py <frozen folder> <P2P-AI-Nodes/Python folder>", file=sys.stderr)
        return 2
    dist, src = (os.path.abspath(a) for a in argv)
    manager_exe = os.path.join(dist, "p2p-node-manager" + EXE)
    node_exe = os.path.join(dist, "p2pnode" + EXE)
    for path in (manager_exe, node_exe):
        if not os.path.isfile(path):
            print("FAIL missing " + path)
            return 1
    # The mocks import p2pnode (for its signing helpers) and cryptography, both from the source tree / build venv.
    sys.path[:0] = [os.path.join(src, "tests"), src]
    from mocks import MockGateway, MockOllama  # noqa: E402 (path set just above)

    failures = []

    def check(name, ok, detail=""):
        print(("PASS " if ok else "FAIL ") + name + (": " + detail if detail else ""), flush=True)
        if not ok:
            failures.append(name)

    gw = MockGateway()
    ollama = MockOllama({"llama3.2:1b": "a" * 64})
    tmp = tempfile.mkdtemp(prefix="p2p-smoke-")
    manager = None
    node_pid = None  # set while a node this test started may still be running
    try:
        with socket_port() as status_port:
            pass
        cfg = os.path.join(tmp, "node.json")
        with open(cfg, "w", encoding="utf-8") as f:
            json.dump({"node_name": "frozen-smoke", "gateway_url": gw.url, "gateway_id": "gw-1",
                       "gateway_public_key_hex": gw.pub.hex(), "ollama_url": ollama.url,
                       "status_listen": "127.0.0.1:%d" % status_port, "max_cpu_util_pct": 100}, f)
        # P2P_NODE_GPU_PROBE=0: the node must not probe this machine's GPU (deterministic, no tool windows).
        env = dict(os.environ, P2P_NODE_GPU_PROBE="0")
        # SECURITY: absolute path, argument list, no shell (CWE-78, CWE-426).
        manager = subprocess.Popen(  # nosec B603
            [manager_exe, "--config", cfg, "--listen", "127.0.0.1:0", "--no-browser", "--start-node",
             "--log-file", os.path.join(tmp, "manager.log")],
            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, stdin=subprocess.DEVNULL, text=True, env=env, cwd=tmp)
        out = _Lines(manager.stdout)
        dash = out.wait_for("Dashboard: ", 30)
        link = out.wait_for("Sign-in link", 5)
        check("manager started", bool(dash and link), "no Dashboard/Sign-in line within 30 s" if not link else "")
        if not (dash and link):
            return 1
        origin = dash.split()[1]
        url = link.split()[-1]
        host, port = origin[len("http://"):].rsplit(":", 1)

        def req(method, path, headers=None, body=None):
            c = http.client.HTTPConnection(host, int(port), timeout=10)
            try:
                c.request(method, path, body=body, headers={"Host": "%s:%s" % (host, port), **(headers or {})})
                r = c.getresponse()
                return r, r.read()
            finally:
                c.close()

        r, _ = req("GET", url[len(origin):])
        cookie = (r.getheader("Set-Cookie") or "").split(";")[0]
        check("sign-in link", r.status == 303 and cookie.startswith("p2pm_session="), "HTTP %d" % r.status)
        if not cookie:
            return 1
        auth = {"Cookie": cookie}
        r, page = req("GET", "/", auth)
        check("dashboard page", r.status == 200 and b"<script" in page, "HTTP %d" % r.status)
        r, js = req("GET", "/static/app.js", auth)
        check("dashboard script", r.status == 200 and len(js) > 1000, "HTTP %d, %d bytes" % (r.status, len(js)))

        status = {}
        end = time.monotonic() + DEADLINE_S
        while time.monotonic() < end:
            status = json.loads(req("GET", "/api/status", auth)[1])
            if status.get("reachable") and (status.get("status") or {}).get("registered"):
                break
            time.sleep(0.5)
        proc = status.get("process") or {}
        node_pid = proc.get("pid") if proc.get("running") else None
        check("frozen node registered with the mock gateway",
              bool(status.get("reachable") and (status.get("status") or {}).get("registered")),
              "reachable=%s" % status.get("reachable"))
        check("node is the sibling p2pnode program", os.path.basename(node_exe) in str(proc.get("command")),
              str(proc.get("command")))

        logs = json.loads(req("GET", "/api/logs?after=-1", auth)[1])
        check("node log reaches the manager", len(logs.get("lines") or []) > 0, "%d lines" % len(logs.get("lines") or []))

        csrf = json.loads(req("GET", "/api/session", auth)[1])["csrf"]
        r, body = req("POST", "/api/node/stop", {**auth, "Origin": origin, "Content-Type": "application/json",
                                                 "X-P2PM-CSRF": csrf}, b"{}")
        stopped = r.status == 200 and not json.loads(body)["process"]["running"]
        check("stop", stopped, "HTTP %d" % r.status)
        if stopped:
            node_pid = None
            # The manager must have delivered the polite shutdown request (SIGTERM / CTRL_BREAK_EVENT), not fallen
            # back to a hard stop; the exit line is shown for the record.
            time.sleep(0.5)
            lines = json.loads(req("GET", "/api/logs?after=-1", auth)[1]).get("lines") or []
            exit_line = next((x for x in reversed(lines) if "node exited with code" in x), "no exit line")
            check("graceful stop request delivered", not any("graceful stop not possible" in x for x in lines),
                  exit_line)
    finally:
        if manager is not None:
            manager.terminate()  # SIGTERM on POSIX; TerminateProcess on Windows
            try:
                manager.wait(15)
            except subprocess.TimeoutExpired:
                manager.kill()
                manager.wait(5)
                failures.append("manager exit")
                print("FAIL manager did not exit within 15 s")
        if isinstance(node_pid, int) and node_pid > 0:
            # Stop did not confirm, and on Windows terminate() above is a hard kill that leaves the child running:
            # end the node this test started so it does not keep the status port (TerminateProcess on Windows).
            try:
                os.kill(node_pid, signal.SIGTERM)
            except OSError:
                pass
        gw.close()
        ollama.close()
        shutil.rmtree(tmp, ignore_errors=True)
    print("ALL PASS" if not failures else "FAILED: " + ", ".join(failures))
    return 0 if not failures else 1


class socket_port:
    """Context manager that reserves a free loopback TCP port number for the node's status server.

    The port is released before the node binds it; a race with another program is possible but harmless here (the
    node would fail to bind and the check fails loudly).
    """

    def __enter__(self):
        import socket
        self._s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        self._s.bind(("127.0.0.1", 0))
        return self._s.getsockname()[1]

    def __exit__(self, *exc):
        self._s.close()
        return False


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
