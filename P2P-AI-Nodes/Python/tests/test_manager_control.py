"""Tests for the Node Manager's control features: CSRF-protected POST API, config editing, enrollment token,
node start/stop with log capture, and the tray helpers.

Security tests (malicious inputs): cross-site POSTs (missing/foreign Origin, form content types, missing or wrong
CSRF token), oversized and non-object bodies, mass assignment of file paths, type confusion (bool as number,
NaN/Infinity), control characters, symlinked targets, secrets in responses and logs, ANSI escapes in node output,
relative node program paths, and a node that ignores the stop request.
"""
import http.client
import json
import socket
import logging
import os
import pathlib
import stat
import sys
import textwrap

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
from p2pmanager import config_edit, server, supervisor, tray  # noqa: E402

GOOD = {"node_name": "n1", "gateway_url": "https://gw.example", "gateway_id": "gw-1",
        "gateway_public_key_hex": "0" * 64, "status_listen": "127.0.0.1:1", "custom_key": {"kept": True}}
TOKEN = "Tok-" + "x" * 30


@pytest.fixture
def cfg(tmp_path):
    p = tmp_path / "node.json"
    p.write_text(json.dumps(GOOD))
    return p


def fake_node(tmp_path, body):
    """Write a small Python script that stands in for a node program; return its argv."""
    script = tmp_path / "fake_node.py"
    script.write_text(textwrap.dedent(body))
    return [sys.executable, str(script)]


@pytest.fixture
def mgr(cfg, tmp_path):
    node = supervisor.NodeProcess(fake_node(tmp_path, """
        import sys, time
        print("hello from node", flush=True)
        print("colour \\x1b[31mred\\x1b[0m and nul \\x00 end", flush=True)
        time.sleep(60)
    """), str(tmp_path))
    m = server.Manager(str(cfg), "127.0.0.1:0", node=node)
    m.start()
    yield m
    if node.state()["running"]:
        node.stop()
    m.shutdown()


def call(mgr, method, path, body=None, headers=None, raw=None):
    """Send one request; returns (status, parsed JSON or raw bytes)."""
    port = mgr.httpd.server_address[1]
    c = http.client.HTTPConnection("127.0.0.1", port, timeout=20)
    h = {"Host": f"127.0.0.1:{port}"}
    h.update(headers or {})
    data = raw if raw is not None else (json.dumps(body).encode() if body is not None else None)
    c.request(method, path, body=data, headers=h)
    r = c.getresponse()
    out = r.read()
    c.close()
    try:
        return r.status, json.loads(out)
    except ValueError:
        return r.status, out


def signed_in(mgr):
    """Return headers for a signed-in session with a valid CSRF token and Origin."""
    code, h, _ = _login(mgr)
    cookie = h["set-cookie"].split(";")[0]
    status, sess = call(mgr, "GET", "/api/session", headers={"Cookie": cookie})
    assert status == 200 and sess["can_control_node"] is True
    return {"Cookie": cookie, "Origin": mgr.origin, "Content-Type": "application/json",
            "X-P2PM-CSRF": sess["csrf"]}


def _login(mgr):
    port = mgr.httpd.server_address[1]
    c = http.client.HTTPConnection("127.0.0.1", port, timeout=5)
    c.request("GET", mgr.login_url()[len(mgr.origin):], headers={"Host": f"127.0.0.1:{port}"})
    r = c.getresponse()
    r.read()
    c.close()
    return r.status, {k.lower(): v for k, v in r.getheaders()}, None


# ---- CSRF and request hygiene ----

def test_post_requires_session_origin_type_and_csrf(mgr):
    h = signed_in(mgr)
    body = {"changes": {"node_name": "n2"}}
    assert call(mgr, "POST", "/api/config", body, {k: v for k, v in h.items() if k != "Cookie"})[0] == 401
    assert call(mgr, "POST", "/api/config", body, {**h, "Origin": "http://evil.example"})[0] == 403
    assert call(mgr, "POST", "/api/config", body, {k: v for k, v in h.items() if k != "Origin"})[0] == 403
    assert call(mgr, "POST", "/api/config", body, {**h, "Origin": "null"})[0] == 403
    for ctype in ("text/plain", "application/x-www-form-urlencoded", "multipart/form-data; boundary=x"):
        assert call(mgr, "POST", "/api/config", body, {**h, "Content-Type": ctype})[0] == 415
    assert call(mgr, "POST", "/api/config", body, {**h, "X-P2PM-CSRF": ""})[0] == 403
    assert call(mgr, "POST", "/api/config", body, {**h, "X-P2PM-CSRF": "x" * 43})[0] == 403
    other = signed_in(mgr)  # a second session's token does not work for the first session
    assert call(mgr, "POST", "/api/config", body, {**h, "X-P2PM-CSRF": other["X-P2PM-CSRF"]})[0] == 403
    assert call(mgr, "POST", "/api/config", body, {**h, "Host": "evil.example"})[0] == 421
    code, reply = call(mgr, "POST", "/api/config", body, h)
    assert code == 200 and reply["changed"] == ["node_name"]


def test_post_body_limits(mgr):
    h = signed_in(mgr)
    # SECURITY: an oversize body is refused from its Content-Length alone, before any of it is read (CWE-400). The
    # request is sent as headers only: the 413 must arrive without the body. (Sending the whole body would make the
    # server close a socket holding unread bytes, which Windows turns into a reset for the client, WinError 10053.)
    port = mgr.httpd.server_address[1]
    head = (f"POST /api/config HTTP/1.1\r\nHost: 127.0.0.1:{port}\r\n"
            + "".join(f"{k}: {v}\r\n" for k, v in h.items() if k != "Host")
            + f"Content-Length: {config_edit.MAX_BODY_BYTES + 10}\r\n\r\n").encode()
    with socket.create_connection(("127.0.0.1", port), timeout=10) as sock:
        sock.sendall(head)
        reply = b""
        while b"\r\n" not in reply:
            chunk = sock.recv(4096)
            if not chunk:
                break
            reply += chunk
    assert reply.startswith(b"HTTP/1.0 413") or reply.startswith(b"HTTP/1.1 413"), reply[:80]
    assert call(mgr, "POST", "/api/config", headers=h, raw=b"[1,2]")[0] == 400
    assert call(mgr, "POST", "/api/config", headers=h, raw=b"\xff\xfe")[0] == 400
    assert call(mgr, "POST", "/api/nope", {}, h)[0] == 404


# ---- config editing ----

@pytest.mark.parametrize("changes,needle", [
    ({"identity_key_file": "/etc/passwd"}, "cannot be changed"),
    ({"enroll_token_file": "../../x"}, "cannot be changed"),
    ({"status_listen": "0.0.0.0:80"}, "cannot be changed"),
    ({"tls": {"ca_file": "x"}}, "cannot be changed"),
    ({"max_loaded_models": True}, "must be a number"),
    ({"max_loaded_models": 3}, "between 0 and 2"),
    ({"max_loaded_models": 1.5}, "whole number"),
    ({"max_cpu_util_pct": float("nan")}, "finite"),
    ({"max_temp_c": float("inf")}, "finite"),
    ({"allow_pull": "true"}, "true or false"),
    ({"gateway_url": "file:///etc/passwd"}, "http"),
    ({"gateway_url": "https://gw example"}, "http"),
    ({"node_name": "a\nb"}, "control characters"),
    ({"node_name": ""}, "1-64"),
    ({"gateway_public_key_hex": "zz" * 32}, "64 hex"),
    ({"mode": "ROOT"}, "one of"),
    ({"allowed_models": ["ok", "bad name;rm -rf"]}, "model names"),
    ({"allowed_models": "llama"}, "list"),
    ({}, "nothing to change"),
])
def test_update_config_rejects(cfg, changes, needle):
    with pytest.raises(config_edit.EditError) as e:
        config_edit.update_config(str(cfg), changes)
    assert needle in str(e.value)
    assert json.loads(cfg.read_text()) == GOOD  # unchanged on any refusal


def test_update_config_nan_over_http(mgr, cfg):
    h = signed_in(mgr)
    code, reply = call(mgr, "POST", "/api/config", headers=h, raw=b'{"changes": {"max_temp_c": NaN}}')
    assert code == 400 and "finite" in reply["error"]


def test_update_config_keeps_other_keys_and_is_owner_only(cfg):
    changed = config_edit.update_config(str(cfg), {"mode": "PRIVATE", "max_loaded_models": 1.0,
                                                   "allowed_models": [" llama3.2:3b ", "llama3.2:3b"],
                                                   "gateway_public_key_hex": "AB" * 32})
    assert changed == ["allowed_models", "gateway_public_key_hex", "max_loaded_models", "mode"]
    data = json.loads(cfg.read_text())
    assert data["mode"] == "PRIVATE" and data["max_loaded_models"] == 1 and data["custom_key"] == {"kept": True}
    assert data["allowed_models"] == ["llama3.2:3b"] and data["gateway_public_key_hex"] == "ab" * 32
    if os.name == "posix":
        assert stat.S_IMODE(cfg.stat().st_mode) == 0o600
    assert not [p for p in cfg.parent.iterdir() if p.name.startswith(".p2pmanager-")]  # no temp files left


def test_update_config_first_run_creates_file(tmp_path):
    p = tmp_path / "new.json"
    with pytest.raises(config_edit.EditError) as e:
        config_edit.update_config(str(p), {"node_name": "x"})  # incomplete: the node would refuse it
    assert "node would refuse" in str(e.value) and not p.exists()
    config_edit.update_config(str(p), {k: GOOD[k] for k in ("node_name", "gateway_url", "gateway_id",
                                                            "gateway_public_key_hex")})
    from p2pnode import config as node_config
    node_config.load(str(p))  # the node accepts what the GUI wrote


@pytest.mark.skipif(os.name != "posix", reason="symlink creation needs privileges on Windows")
def test_update_config_refuses_symlink(tmp_path):
    real = tmp_path / "real.json"
    real.write_text(json.dumps(GOOD))
    link = tmp_path / "node.json"
    link.symlink_to(real)
    with pytest.raises(config_edit.EditError):
        config_edit.update_config(str(link), {"node_name": "x"})
    assert json.loads(real.read_text()) == GOOD


def test_update_config_refuses_broken_file(tmp_path):
    p = tmp_path / "node.json"
    p.write_text("{not json")
    with pytest.raises(config_edit.EditError):
        config_edit.update_config(str(p), {"node_name": "x"})
    assert p.read_text() == "{not json"


# ---- enrollment token ----

def test_enroll_token_saved_owner_only_and_never_returned(mgr, cfg, caplog):
    h = signed_in(mgr)
    with caplog.at_level(logging.INFO, logger="p2pmanager"):
        code, reply = call(mgr, "POST", "/api/enroll-token", {"token": "  " + TOKEN + "\n"}, h)
    assert code == 200 and reply == {"ok": True, "enroll_token_file": "enroll.token", "restart_needed": False}
    tok = cfg.parent / "enroll.token"
    assert tok.read_text() == TOKEN + "\n"
    if os.name == "posix":
        assert stat.S_IMODE(tok.stat().st_mode) == 0o600
    assert json.loads(cfg.read_text())["enroll_token_file"] == "enroll.token"
    from p2pnode import config as node_config
    assert node_config.read_enroll_token(node_config.load(str(cfg))["enroll_token_file"]) == TOKEN
    cookie = {"Cookie": h["Cookie"]}
    for path in ("/api/config", "/api/status", "/api/logs"):
        assert TOKEN.encode() not in json.dumps(call(mgr, "GET", path, headers=cookie)[1]).encode()
    assert TOKEN not in caplog.text
    # A second token replaces the first in the same file.
    assert call(mgr, "POST", "/api/enroll-token", {"token": TOKEN + "2"}, h)[0] == 200
    assert tok.read_text() == TOKEN + "2\n"


@pytest.mark.parametrize("token", ["short", "x" * 513, "has space in it 12345", "tab\tinside-token-1234", 12345,
                                   "ünïcödé-token-123456", None])
def test_enroll_token_rejects(cfg, token):
    with pytest.raises(config_edit.EditError):
        config_edit.set_enroll_token(str(cfg), token)
    assert not (cfg.parent / "enroll.token").exists()


def test_enroll_token_needs_config_first(tmp_path):
    with pytest.raises(config_edit.EditError) as e:
        config_edit.set_enroll_token(str(tmp_path / "missing.json"), TOKEN)
    assert "settings first" in str(e.value)


# ---- node supervision ----

def test_node_start_stop_and_logs(mgr):
    h = signed_in(mgr)
    code, reply = call(mgr, "POST", "/api/node/start", {}, h)
    assert code == 200 and reply["process"]["running"] and reply["process"]["pid"]
    assert call(mgr, "POST", "/api/node/start", {}, h)[0] == 409  # already running
    import time
    for _ in range(100):
        logs = call(mgr, "GET", "/api/logs?after=-1", headers={"Cookie": h["Cookie"]})[1]
        if any("hello from node" in line for line in logs["lines"]) and len(logs["lines"]) >= 3:
            break
        time.sleep(0.05)
    text = "\n".join(logs["lines"])
    assert "hello from node" in text and "\x1b" not in text and "\x00" not in text
    after = logs["next"]
    assert call(mgr, "GET", f"/api/logs?after={after}", headers={"Cookie": h["Cookie"]})[1]["lines"] == []
    for bad in ("abc", "1e9", "9" * 20, "--1"):
        assert call(mgr, "GET", "/api/logs?after=" + bad, headers={"Cookie": h["Cookie"]})[0] == 200
    snap = call(mgr, "GET", "/api/status", headers={"Cookie": h["Cookie"]})[1]
    assert snap["process"]["running"] is True and snap["process"]["command"] == os.path.basename(sys.executable)
    code, reply = call(mgr, "POST", "/api/node/stop", {}, h)
    assert code == 200 and not reply["process"]["running"]
    assert call(mgr, "POST", "/api/node/stop", {}, h)[0] == 409


@pytest.mark.skipif(os.name != "posix", reason="SIGTERM handling differs on Windows (terminate is a hard kill)")
def test_stop_kills_a_node_that_ignores_terminate(tmp_path):
    node = supervisor.NodeProcess(fake_node(tmp_path, """
        import signal, time
        signal.signal(signal.SIGTERM, signal.SIG_IGN)
        print("ready", flush=True)
        time.sleep(60)
    """), str(tmp_path))
    node.start()
    import time
    for _ in range(100):
        if any("ready" in line for line in node.logs()["lines"]):
            break
        time.sleep(0.05)
    t0 = time.monotonic()
    ok, _ = node.stop(timeout=1)
    assert ok and not node.state()["running"] and time.monotonic() - t0 < 8


@pytest.mark.skipif(os.name != "posix", reason="POSIX stop request is SIGTERM")
def test_stop_lets_the_node_shut_down_gracefully(tmp_path):
    """Stop asks first (SIGTERM): a node that handles it finishes its shutdown and exits 0, it is not killed."""
    node = supervisor.NodeProcess(fake_node(tmp_path, """
        import signal, sys, time
        def bye(*_):
            print("graceful shutdown", flush=True)
            sys.exit(0)
        signal.signal(signal.SIGTERM, bye)
        print("ready", flush=True)
        time.sleep(60)
    """), str(tmp_path))
    node.start()
    import time
    for _ in range(100):
        if any("ready" in line for line in node.logs()["lines"]):
            break
        time.sleep(0.05)
    ok, _ = node.stop(timeout=5)
    for _ in range(100):
        if any("exited with code" in line for line in node.logs()["lines"]):
            break
        time.sleep(0.05)
    lines = node.logs()["lines"]
    assert ok and node.state()["exit_code"] == 0
    assert any("graceful shutdown" in line for line in lines)


class _FakeProc:
    pid = 4242

    def __init__(self):
        self.calls = []

    def send_signal(self, sig):
        self.calls.append(("signal", sig))

    def terminate(self):
        self.calls.append(("terminate",))


def test_windows_stop_request_paths(monkeypatch, tmp_path):
    """Windows: CTRL_BREAK to the node's own group (shared console: send_signal; own hidden console: attach and send);
    a request that cannot be delivered falls back to a hard stop instead of leaving the node running."""
    monkeypatch.setattr(supervisor, "_WINDOWS", True)
    node = supervisor.NodeProcess(["x"], str(tmp_path))
    sent = []
    monkeypatch.setattr(supervisor, "_ctrl_break_in_console", lambda pid: sent.append(pid))

    proc = _FakeProc()
    node._own_console = False
    node._request_stop(proc)
    assert proc.calls == [("signal", supervisor.CTRL_BREAK)] and sent == []

    proc = _FakeProc()
    node._own_console = True
    node._request_stop(proc)
    assert proc.calls == [] and sent == [4242]

    def fail(pid):
        raise OSError(6, "AttachConsole failed")
    monkeypatch.setattr(supervisor, "_ctrl_break_in_console", fail)
    proc = _FakeProc()
    node._request_stop(proc)
    assert proc.calls == [("terminate",)]
    assert any("graceful stop not possible" in line for line in node.logs()["lines"])


def test_windows_popen_kwargs(monkeypatch):
    """Own console: hidden window, new console, new group. Shared console: only a new group (no window either way)."""
    class _SI:
        dwFlags = 0
        wShowWindow = 1
    for name, value in (("STARTUPINFO", _SI), ("STARTF_USESHOWWINDOW", 1), ("CREATE_NEW_CONSOLE", 0x10),
                        ("CREATE_NEW_PROCESS_GROUP", 0x200)):
        monkeypatch.setattr(supervisor.subprocess, name, value, raising=False)
    own = supervisor._windows_popen_kwargs(True)
    assert own["creationflags"] == 0x210 and own["startupinfo"].wShowWindow == 0
    assert own["startupinfo"].dwFlags & 1
    assert supervisor._windows_popen_kwargs(False) == {"creationflags": 0x200}


def test_node_exit_code_reported(tmp_path):
    node = supervisor.NodeProcess(fake_node(tmp_path, "import sys; print('bad config'); sys.exit(2)"), str(tmp_path))
    node.start()
    import time
    for _ in range(100):
        if not node.state()["running"]:
            break
        time.sleep(0.05)
    for _ in range(100):  # the log pump records the exit line shortly after the process ends
        if any("exited with code 2" in line for line in node.logs()["lines"]):
            break
        time.sleep(0.05)
    assert node.state()["exit_code"] == 2
    assert any("exited with code 2" in line for line in node.logs()["lines"])


def test_node_start_failure_is_reported(tmp_path):
    node = supervisor.NodeProcess([str(tmp_path / "does-not-exist")], str(tmp_path))
    ok, msg = node.start()
    assert not ok and msg == "could not start the node" and not node.state()["running"]


def test_log_ring_buffer_bounded(tmp_path):
    node = supervisor.NodeProcess(fake_node(tmp_path, f"""
        for i in range({supervisor.MAX_LOG_LINES + 500}):
            print("line", i, "x" * {supervisor.MAX_LINE_CHARS + 100})
    """), str(tmp_path))
    node.start()
    import time
    for _ in range(200):
        if node.state()["exit_code"] is not None and any("exited" in x for x in node.logs()["lines"][-1:]):
            break
        time.sleep(0.05)
    lines = node.logs(-1, limit=10 ** 6)["lines"]
    assert len(lines) <= supervisor.MAX_LOG_LINES
    assert max(len(x) for x in lines) <= supervisor.MAX_LINE_CHARS


@pytest.mark.parametrize("exe", ["p2pnode", "./p2pnode", "", None])
def test_custom_node_exe_must_be_absolute_file(tmp_path, exe):
    with pytest.raises(ValueError):
        supervisor.custom_node_argv(exe, str(tmp_path / "node.json"))


def test_custom_node_exe_ok(tmp_path):
    exe = tmp_path / "p2pnode"
    exe.write_text("")
    argv = supervisor.custom_node_argv(str(exe), "node.json")
    assert argv[0] == str(exe) and argv[1] == "--config" and os.path.isabs(argv[2])


def test_no_node_control(cfg):
    m = server.Manager(str(cfg), "127.0.0.1:0")
    m.start()
    try:
        h = signed_in_no_control(m)
        assert call(m, "POST", "/api/node/start", {}, h)[0] == 409
        assert call(m, "GET", "/api/logs", headers={"Cookie": h["Cookie"]})[1] == {"next": -1, "lines": []}
    finally:
        m.shutdown()


def signed_in_no_control(m):
    _, h, _ = _login(m)
    cookie = h["set-cookie"].split(";")[0]
    sess = call(m, "GET", "/api/session", headers={"Cookie": cookie})[1]
    assert sess["can_control_node"] is False
    return {"Cookie": cookie, "Origin": m.origin, "Content-Type": "application/json", "X-P2PM-CSRF": sess["csrf"]}


def test_cli_mutually_exclusive(cfg):
    from p2pmanager.__main__ import main
    assert main(["--config", str(cfg), "--node-exe", "relative", "--no-browser", "--listen", "127.0.0.1:0"]) == 2
    assert main(["--config", str(cfg), "--start-node", "--no-node-control"]) == 2


# ---- tray helpers (pure functions; the icon itself is checked in a desktop session) ----

def test_tray_state_mapping():
    assert tray.state_of({"reachable": False}) == "stopped"
    assert tray.state_of({"reachable": True, "healthy": True, "status": {"registered": True}}) == "online"
    assert tray.state_of({"reachable": True, "healthy": True, "status": {"registered": False}}) == "warn"
    assert tray.state_of({"reachable": True, "healthy": False, "status": {"registered": True}}) == "warn"


def test_tray_icon_image():
    pytest.importorskip("PIL")
    for state in tray.COLOURS:
        img = tray.make_icon_image(state)
        # The status light sits in the lower-right corner over the packaged logo.
        c = int((256 - 256 * 0.23 - 256 * 0.01) / 4)
        assert img.size == (64, 64) and img.getpixel((c, c))[:3] == tray.COLOURS[state]
        # The logo (not the old plain disc) is the background: the upper-left Node badge is magenta-ish, opaque.
        assert img.getpixel((12, 12))[3] == 255


def test_tray_icon_falls_back_without_logo(monkeypatch):
    """A source checkout without the logo PNG still gets a usable status icon (centre pixel = state colour)."""
    pytest.importorskip("PIL")
    monkeypatch.setattr(tray, "TRAY_LOGO", "/nonexistent/logo-tray.png")
    monkeypatch.setattr(tray, "APP_LOGO", "/nonexistent/logo-node.png")
    for state in tray.COLOURS:
        img = tray.make_icon_image(state)
        assert img.getpixel((32, 32))[:3] == tray.COLOURS[state]
    assert tray.make_app_icon(64).size == (64, 64)


def test_app_icon_is_packaged_logo():
    pytest.importorskip("PIL")
    img = tray.make_app_icon(256)
    assert img.size == (256, 256) and img.mode == "RGBA"
    assert img.getpixel((0, 0))[3] == 0  # transparent background


# ---- packaged-build helpers ----

def test_default_node_argv_frozen(monkeypatch, tmp_path):
    """A frozen manager runs the p2pnode program installed next to it, found by its own path (not PATH)."""
    exe_name = "p2pnode.exe" if os.name == "nt" else "p2pnode"
    manager = tmp_path / ("p2p-node-manager.exe" if os.name == "nt" else "p2p-node-manager")
    manager.write_text("")
    monkeypatch.setattr(sys, "frozen", True, raising=False)
    monkeypatch.setattr(sys, "executable", str(manager))
    argv = supervisor.default_node_argv("node.json")
    assert argv[:2] == [str(manager), "run-node"] and os.path.isabs(argv[-1])  # no sibling yet: run-node fallback
    (tmp_path / exe_name).write_text("")
    argv = supervisor.default_node_argv("node.json")
    assert argv[0] == str(tmp_path / exe_name) and argv[1] == "--config" and os.path.isabs(argv[2])


def test_default_node_argv_source():
    argv = supervisor.default_node_argv("node.json")
    assert argv[:3] == [sys.executable, "-m", "p2pnode"] and os.path.isabs(argv[-1])


@pytest.fixture
def restore_logging():
    root = logging.getLogger()
    handlers, level = root.handlers[:], root.level
    yield
    for h in root.handlers:
        if h not in handlers:
            h.close()
    root.handlers[:] = handlers
    root.setLevel(level)


def test_log_file_rotating_and_owner_only(tmp_path, restore_logging):
    from p2pmanager import __main__ as cli
    log_file = tmp_path / "logs" / "manager.log"
    cli._setup_logging(str(log_file), str(tmp_path / "node.json"))
    logging.getLogger("p2pmanager").info("audit event for the test")
    for h in logging.getLogger().handlers:
        h.flush()
    assert "audit event for the test" in log_file.read_text()
    if os.name == "posix":
        assert stat.S_IMODE(log_file.parent.stat().st_mode) == 0o700


def test_log_file_default_without_console(tmp_path, monkeypatch, restore_logging):
    """A windowed build has no stderr; the audit log then goes next to the config instead of being lost."""
    from p2pmanager import __main__ as cli
    monkeypatch.setattr(sys, "stderr", None)
    cli._setup_logging(None, str(tmp_path / "node.json"))
    logging.getLogger("p2pmanager").warning("refused something")
    for h in logging.getLogger().handlers:
        h.flush()
    assert "refused something" in (tmp_path / "logs" / "manager.log").read_text()
