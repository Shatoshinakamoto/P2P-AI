"""run_job / cancel_run forwarding to a p2psandbox runner (p2pnode/sandbox.py), against a fake runner on a Unix socket.

Security coverage: deny by default without sandbox_socket; DISABLED and the mode's origin rule refuse; a public-network
job needs serve_public_network while cancel_run does not; the signed envelope reaches the runner unchanged (the node
never rewrites it); one job at a time; inputs by reference and workspace snapshots are refused because this node does
not list them; an oversized or non-JSON runner answer and an unknown runner error code become fixed errors; a bad
sandbox_socket stops start-up.
"""
import json
import os
import pathlib
import shutil
import socket
import socketserver
import sys
import tempfile
import threading
from http.server import BaseHTTPRequestHandler

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).parent))
sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
from mocks import MockGateway, MockOllama, wait_for  # noqa: E402
from p2pnode import config, sandbox  # noqa: E402
from p2pnode.node import Node  # noqa: E402

pytestmark = pytest.mark.skipif(not hasattr(socket, "AF_UNIX") or sys.platform == "win32", reason="needs Unix sockets")

INFO = {"runner_version": "test", "network": "none", "features": ["inputs_v1"], "platform": {"capabilities_version": 1}}


class FakeRunner:
    """A p2psandbox stand-in: records each request body and answers from ``self.reply`` (status, bytes)."""

    def __init__(self, path):
        self.path, self.seen, self.gate = path, [], threading.Event()
        self.gate.set()
        self.reply = {"/v1/sandbox/run": (200, json.dumps({"ok": True, "evidence": {"status": "succeeded"},
                                                           "artifact_zip_b64": "UEs="}).encode()),
                      "/v1/sandbox/cancel": (200, b'{"ok": true, "cancelled": true}')}
        runner = self

        class H(BaseHTTPRequestHandler):
            def address_string(self):
                return "unix"

            def _send(self, status, data):
                self.send_response(status)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

            def do_GET(self):
                self._send(200, json.dumps(INFO).encode())

            def do_POST(self):
                body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
                runner.seen.append((self.path, body))
                runner.gate.wait(5)
                self._send(*runner.reply[self.path])

            def log_message(self, *a):
                pass

        class S(socketserver.ThreadingMixIn, socketserver.UnixStreamServer):
            daemon_threads = True

        self.srv = S(path, H)
        threading.Thread(target=self.srv.serve_forever, daemon=True).start()

    def close(self):
        self.gate.set()
        self.srv.shutdown()
        self.srv.server_close()


@pytest.fixture
def sbx():
    # A short folder: a Unix socket path is at most about 100 bytes.
    d = tempfile.mkdtemp(prefix="sbx", dir="/tmp")
    os.chmod(d, 0o700)
    gw = MockGateway()
    ol = MockOllama({"llama3.2:1b": "1" * 64})
    r = FakeRunner(os.path.join(d, "s.sock"))

    def make(**over):
        base = {"node_name": "t", "gateway_url": gw.url, "gateway_id": "gw-1", "gateway_public_key_hex": gw.pub.hex(),
                "identity_key_file": os.path.join(d, "k"), "ollama_url": ol.url, "status_listen": "",
                "hardware": {"cpu_cores": 4, "ram_gb": 16, "gpus": []}, "max_cpu_util_pct": 100,
                "max_ram_util_pct": 100, "sandbox_socket": r.path}
        base.update(over)
        return Node(config.parse(json.dumps(base)))

    yield gw, r, make
    r.close()
    gw.close()
    ol.close()
    shutil.rmtree(d, ignore_errors=True)


def cmd(i, t, **body):
    return {"command_id": i, "type": t, t: body}


def job(**extra):
    return dict({"job_id": "j1", "wall_s": 30, "steps": [{"argv": ["true"]}]}, **extra)


def test_capabilities_carry_the_runner_record(sbx):
    gw, r, make = sbx
    n = make()
    n.cycle()
    assert gw.capabilities["sandbox"]["network"] == "none"
    assert gw.capabilities["sandbox"]["node_features"] == []  # no inputs_v1 / workspace_v1 from this node
    n.shutdown()


def test_run_job_forwards_the_signed_envelope_unchanged(sbx):
    gw, r, make = sbx
    n = make()
    n.cycle()
    gw.send(cmd("r1", "run_job", **job()))
    sent = gw.queue[-1]
    n.cycle()
    wait_for(lambda: "r1" in gw.results)
    assert gw.results["r1"]["ok"] is True
    assert gw.results["r1"]["result"] == {"evidence": {"status": "succeeded"}, "artifact_zip_b64": "UEs="}
    assert r.seen[0] == ("/v1/sandbox/run", {"envelope": sent})
    gw.send(cmd("c1", "cancel_run", job_id="j1"))
    n.cycle()
    wait_for(lambda: "c1" in gw.results)
    assert gw.results["c1"] == {"command_id": "c1", "ok": True, "result": {"cancelled": True}}
    assert r.seen[1][0] == "/v1/sandbox/cancel"
    n.shutdown()


def test_refusals(sbx):
    gw, r, make = sbx
    off = make(sandbox_socket="", identity_key_file=os.path.join(os.path.dirname(r.path), "k2"))
    off.cycle()
    assert "sandbox" not in gw.capabilities
    gw.send(cmd("a", "run_job", **job()))
    gw.send(cmd("b", "cancel_run", job_id="j1"))
    off.cycle()
    assert gw.results["a"]["error"] == {"code": "permission_denied", "message": "sandbox_disabled"}
    assert gw.results["b"]["error"]["message"] == "sandbox_disabled"
    off.shutdown()

    n = make(mode="ADMIN_ONLY")
    n.cycle()
    gw.send(cmd("o", "run_job", **job(origin="owner")))
    gw.send(cmd("p", "run_job", **job(origin="public_network")))  # serve_public_network is off
    gw.send(cmd("i", "run_job", **job(origin="admin", inputs=[{"path": "a", "sha256": "0" * 64, "bytes": 1,
                                                               "file_id": "f"}], input_grant="0" * 64)))
    gw.send(cmd("w", "run_job", **job(origin="admin", workspace={"project_id": "p"})))
    n.cycle()
    assert gw.results["o"]["error"]["message"] == "origin_denied"
    assert gw.results["p"]["error"]["message"] == "origin_denied"
    assert gw.results["i"]["error"]["code"] == "failed_precondition"
    assert gw.results["w"]["error"]["code"] == "failed_precondition"
    assert r.seen == []  # nothing reached the runner
    # cancel_run is not subject to the public-network opt-in (it starts no work)
    gw.send(cmd("pc", "cancel_run", job_id="j1", origin="public_network"))
    n.cycle()
    wait_for(lambda: "pc" in gw.results)
    assert gw.results["pc"]["ok"] is True
    n.shutdown()


def test_one_job_at_a_time(sbx):
    gw, r, make = sbx
    n = make()
    n.cycle()
    r.gate.clear()
    gw.send(cmd("r1", "run_job", **job()))
    n.cycle()
    wait_for(lambda: len(r.seen) == 1)
    gw.send(cmd("r2", "run_job", **job(job_id="j2")))
    n.cycle()
    assert gw.results["r2"]["error"] == {"code": "resource_exhausted", "message": "sandbox busy"}
    r.gate.set()
    wait_for(lambda: "r1" in gw.results)
    assert gw.results["r1"]["ok"] is True
    n.shutdown()


def test_runner_answers_are_bounded_and_codes_allow_listed(sbx, monkeypatch):
    gw, r, make = sbx
    n = make()
    n.cycle()
    cases = [((200, b"not json"), ("internal", "sandbox answer invalid")),
             ((400, b'{"ok": false, "error": {"code": "evil_code", "message": "' + b"x" * 300 + b'"}}'),
              ("internal", "sandbox refused the job")),
             ((403, b'{"ok": false, "error": {"code": "replay", "message": "replay"}}'), ("replay", "replay"))]
    for i, (reply, want) in enumerate(cases):
        r.reply["/v1/sandbox/run"] = reply
        gw.send(cmd(f"r{i}", "run_job", **job(job_id=f"j{i}")))
        n.cycle()
        wait_for(lambda: f"r{i}" in gw.results)
        assert gw.results[f"r{i}"]["error"] == {"code": want[0], "message": want[1]}, reply
    monkeypatch.setattr(sandbox, "MAX_RUN_RESPONSE", 64)
    r.reply["/v1/sandbox/run"] = (200, json.dumps({"ok": True, "evidence": "y" * 200}).encode())
    gw.send(cmd("big", "run_job", **job(job_id="jb")))
    n.cycle()
    wait_for(lambda: "big" in gw.results)
    assert gw.results["big"]["error"] == {"code": "internal", "message": "sandbox answer too large"}
    n.shutdown()


def test_unreachable_runner(sbx):
    gw, r, make = sbx
    n = make(sandbox_socket=os.path.join(os.path.dirname(r.path), "missing.sock"),
             identity_key_file=os.path.join(os.path.dirname(r.path), "k3"))
    n.cycle()
    assert "sandbox" not in gw.capabilities
    gw.send(cmd("r", "run_job", **job()))
    n.cycle()
    wait_for(lambda: "r" in gw.results)
    assert gw.results["r"]["error"] == {"code": "unavailable", "message": "sandbox unreachable"}
    n.shutdown()


@pytest.mark.parametrize("bad", ["relative.sock", "/" + "a" * 100, 5, "/a\0b"])
def test_bad_sandbox_socket_is_refused(bad):
    base = {"node_name": "t", "gateway_url": "http://127.0.0.1:1", "gateway_id": "gw-1",
            "gateway_public_key_hex": "0" * 64, "sandbox_socket": bad}
    with pytest.raises(config.ConfigError):
        config.parse(json.dumps(base))


def test_wall_timeout():
    assert sandbox.wall_timeout({"wall_s": 60}) == 90
    for bad in (None, 0, -1, 3601, True, "60"):
        assert sandbox.wall_timeout({"wall_s": bad}) == 3630
