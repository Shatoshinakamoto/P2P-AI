"""run_job / cancel_run forwarding to a p2psandbox runner (p2pnode/sandbox.py), against a fake runner on a Unix socket.

Security coverage: deny by default without sandbox_socket; DISABLED and the mode's origin rule refuse; a public-network
job needs serve_public_network while cancel_run does not; the signed envelope reaches the runner unchanged (the node
never rewrites it); one job at a time; process sessions (sessions_v1) are forwarded unchanged, close and stop work in
every mode, other operations follow the mode and origin rule, and only known runner error codes pass; workspace snapshots are refused unless workspace_root is set, and with it the node lists sync_v1/prune_v1 and
workspace_v1, answers workspace_materialize/drop/prune under the mode and origin rule, and passes a verified copy to the
runner as workspace_files next to the unchanged envelope (a missing copy never reaches the runner); inputs by
reference (inputs_v1) are downloaded with the session token and the grant, checked against the signed size and SHA-256
and passed as input_data, and a changed file, a revoked grant, a bad list and repeated 503s fail with fixed errors
before anything reaches the runner; an oversized or non-JSON runner answer and an unknown runner error code become fixed errors; a bad
sandbox_socket stops start-up.
"""
import base64
import hashlib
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
from p2pnode import config, sandbox, workspace  # noqa: E402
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
                      "/v1/sandbox/cancel": (200, b'{"ok": true, "cancelled": true}'),
                      "/v1/sandbox/session/open": (200, json.dumps({"ok": True, "session": {"session_id": "s1"}}).encode()),
                      "/v1/sandbox/session/op": (200, json.dumps({"ok": True, "result": {"proc": {"proc_id": "p1"}}}).encode())}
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
    # inputs by reference and process sessions; no workspace_v1 without workspace_root
    assert gw.capabilities["sandbox"]["node_features"] == ["inputs_v1", "sessions_v1"]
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
    gw.send(cmd("w", "run_job", **job(origin="admin", workspace={"project_id": "p"})))
    n.cycle()
    assert gw.results["o"]["error"]["message"] == "origin_denied"
    assert gw.results["p"]["error"]["message"] == "origin_denied"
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


# ---- inputs by reference (inputs_v1) ----
import base64  # noqa: E402
import hashlib  # noqa: E402

GRANT = "ab" * 32


def _input(fid, data, path="data/in.txt"):
    return {"path": path, "sha256": hashlib.sha256(data).hexdigest(), "bytes": len(data), "file_id": fid}


def test_inputs_are_downloaded_checked_and_passed_to_the_runner(sbx):
    gw, r, make = sbx
    a, b = b"first file\n", bytes(range(256)) * 10
    gw.files = {"1" * 32: a, "2" * 32: b}
    gw.file_grant = GRANT
    n = make()
    n.cycle()
    gw.send(cmd("r1", "run_job", **job(inputs=[_input("1" * 32, a), _input("2" * 32, b, "bin/b")],
                                       input_grant=GRANT)))
    sent = gw.queue[-1]
    n.cycle()
    assert wait_for(lambda: "r1" in gw.results)
    assert gw.results["r1"]["ok"] is True
    # SECURITY: the envelope is unchanged and the content goes next to it, in the signed order.
    assert r.seen[0] == ("/v1/sandbox/run", {"envelope": sent, "input_data": [base64.b64encode(a).decode(),
                                                                              base64.b64encode(b).decode()]})
    # The grant went to the gateway with each download, and only for the listed files.
    assert gw.file_requests == [("1" * 32, GRANT), ("2" * 32, GRANT)]
    n.shutdown()


def test_a_changed_or_revoked_input_never_reaches_the_runner(sbx):
    gw, r, make = sbx
    good = b"the signed content"
    gw.files = {"1" * 32: b"something else!!!!", "3" * 32: good}
    gw.file_grant = GRANT
    n = make()
    n.cycle()
    gw.send(cmd("changed", "run_job", **job(inputs=[_input("1" * 32, good)], input_grant=GRANT)))
    n.cycle()
    assert wait_for(lambda: "changed" in gw.results)
    assert gw.results["changed"]["error"] == {"code": "aborted",
                                              "message": "a run input changed or is no longer granted"}
    gw.file_grant = "cd" * 32  # the gateway revoked the grant (run ended)
    gw.send(cmd("revoked", "run_job", **job(job_id="j2", inputs=[_input("3" * 32, good)], input_grant=GRANT)))
    n.cycle()
    assert wait_for(lambda: "revoked" in gw.results)
    assert gw.results["revoked"]["error"]["code"] == "aborted"
    gw.send(cmd("gone", "run_job", **job(job_id="j3", inputs=[_input("9" * 32, good)], input_grant=GRANT)))
    n.cycle()
    assert wait_for(lambda: "gone" in gw.results)
    assert gw.results["gone"]["error"]["code"] == "aborted"
    # A longer file than signed is refused too (read stops at the signed size plus one byte).
    gw.files["4" * 32] = good + b"x"
    gw.file_grant = GRANT
    gw.send(cmd("long", "run_job", **job(job_id="j4", inputs=[_input("4" * 32, good)], input_grant=GRANT)))
    n.cycle()
    assert wait_for(lambda: "long" in gw.results)
    assert gw.results["long"]["error"]["code"] == "aborted"
    assert r.seen == []
    n.shutdown()


def test_busy_gateway_is_retried_then_given_up(sbx):
    gw, r, make = sbx
    data = b"x" * 100
    gw.files, gw.file_grant = {"5" * 32: data}, GRANT
    gw.file_status = [503]
    n = make()
    n.cycle()
    gw.send(cmd("retry", "run_job", **job(inputs=[_input("5" * 32, data)], input_grant=GRANT)))
    n.cycle()
    assert wait_for(lambda: "retry" in gw.results)
    assert gw.results["retry"]["ok"] is True  # one 503 with Retry-After: 1, then the file
    assert len(gw.file_requests) == 2
    gw.file_status = [503] * 5
    gw.send(cmd("busy", "run_job", **job(job_id="j2", inputs=[_input("5" * 32, data)], input_grant=GRANT)))
    n.cycle()
    assert wait_for(lambda: "busy" in gw.results, timeout=15)
    assert gw.results["busy"]["error"] == {"code": "unavailable", "message": "run inputs could not be downloaded"}
    assert len(r.seen) == 1
    n.shutdown()


@pytest.mark.parametrize("extra,msg", [
    ({"inputs": "x", "input_grant": GRANT}, "inputs must be a list of at most 256"),
    ({"inputs": [{}] * 257, "input_grant": GRANT}, "inputs must be a list of at most 256"),
    ({"inputs": [{"sha256": "0" * 64, "bytes": 1, "file_id": "1" * 32}]}, "input_grant is invalid"),
    ({"inputs": [{"sha256": "0" * 64, "bytes": 1, "file_id": "1" * 32}], "input_grant": "AB" * 32},
     "input_grant is invalid"),
    ({"inputs": ["x"], "input_grant": GRANT}, "inputs[] must be objects"),
    ({"inputs": [{"sha256": "0" * 64, "bytes": True, "file_id": "1" * 32}], "input_grant": GRANT},
     "inputs[].bytes is invalid"),
    ({"inputs": [{"sha256": "0" * 64, "bytes": 1.5, "file_id": "1" * 32}], "input_grant": GRANT},
     "inputs[].bytes is invalid"),
    ({"inputs": [{"sha256": "0" * 64, "bytes": -1, "file_id": "1" * 32}], "input_grant": GRANT},
     "inputs[].bytes is invalid"),
    ({"inputs": [{"sha256": "0" * 63, "bytes": 1, "file_id": "1" * 32}], "input_grant": GRANT},
     "inputs[] has an invalid sha256 or file_id"),
    ({"inputs": [{"sha256": "0" * 64, "bytes": 1, "file_id": "../../etc"}], "input_grant": GRANT},
     "inputs[] has an invalid sha256 or file_id"),
    ({"inputs": [{"sha256": "0" * 64, "bytes": 40 << 20, "file_id": "1" * 32},
                 {"sha256": "0" * 64, "bytes": 30 << 20, "file_id": "2" * 32}], "input_grant": GRANT},
     "inputs are larger than this node accepts"),
])
def test_bad_input_lists_are_refused_before_any_download(extra, msg):
    with pytest.raises(sandbox.SandboxError) as e:
        sandbox.parse_run_inputs(job(**extra))
    assert (e.value.code, e.value.message) == ("invalid_argument", msg)


def test_no_or_empty_inputs_need_no_grant():
    assert sandbox.parse_run_inputs(job()) == ([], "")
    assert sandbox.parse_run_inputs(job(inputs=[])) == ([], "")
    assert sandbox.parse_run_inputs(job(inputs=None)) == ([], "")


def test_expired_session_makes_the_node_register_again(sbx):
    gw, r, make = sbx
    data = b"y"
    gw.files, gw.file_grant = {"6" * 32: data}, GRANT
    n = make()
    n.cycle()
    real = gw.token
    gw.token = "rotated"  # the gateway forgot the session: 401 on the download
    n.handle_run_job(None, {"command_id": "s1"}, job(inputs=[_input("6" * 32, data)], input_grant=GRANT))
    assert wait_for(lambda: n.registered is False)  # 401 on the download
    assert wait_for(lambda: not n._sandbox_busy.locked())
    gw.token = real
    assert r.seen == []
    n.shutdown()


# ---- process sessions (sessions_v1) ----


def test_sessions_are_forwarded_unchanged(sbx):
    gw, r, make = sbx
    n = make()
    n.cycle()
    gw.send(cmd("o1", "session_open", session_id="s1", idle_s=60))
    sent_open = gw.queue[-1]
    gw.send(cmd("o2", "session_op", session_id="s1", op="start", argv=["python3", "-u", "-i"]))
    sent_op = gw.queue[-1]
    n.cycle()
    wait_for(lambda: "o1" in gw.results and "o2" in gw.results)
    assert gw.results["o1"] == {"command_id": "o1", "ok": True, "result": {"session": {"session_id": "s1"}}}
    assert gw.results["o2"] == {"command_id": "o2", "ok": True, "result": {"proc": {"proc_id": "p1"}}}
    # SECURITY: the node never rewrites an envelope; the runner verifies the gateway's signature itself.
    assert ("/v1/sandbox/session/open", {"envelope": sent_open}) in r.seen
    assert ("/v1/sandbox/session/op", {"envelope": sent_op}) in r.seen
    n.shutdown()


def test_session_refusals_and_ending_in_any_mode(sbx):
    gw, r, make = sbx
    off = make(sandbox_socket="", identity_key_file=os.path.join(os.path.dirname(r.path), "k2"))
    off.cycle()
    gw.send(cmd("a", "session_open", session_id="s1"))
    off.cycle()
    assert gw.results["a"]["error"] == {"code": "permission_denied", "message": "sandbox_disabled"}
    off.shutdown()

    n = make(mode="DISABLED", identity_key_file=os.path.join(os.path.dirname(r.path), "k3"))
    n.cycle()
    gw.send(cmd("d", "session_open", session_id="s1"))
    gw.send(cmd("ds", "session_op", session_id="s1", op="start", argv=["true"]))
    gw.send(cmd("dc", "session_op", session_id="s1", op="close"))
    gw.send(cmd("dt", "session_op", session_id="s1", op="stop", proc_id="p1"))
    n.cycle()
    wait_for(lambda: "dc" in gw.results and "dt" in gw.results)
    assert gw.results["d"]["error"]["message"] == "disabled"
    assert gw.results["ds"]["error"]["message"] == "disabled"
    # SECURITY: a node switched off can still end work it started (close and stop).
    assert gw.results["dc"]["ok"] is True and gw.results["dt"]["ok"] is True
    n.shutdown()

    r.seen.clear()
    m = make(mode="ADMIN_ONLY", identity_key_file=os.path.join(os.path.dirname(r.path), "k4"))
    m.cycle()
    gw.send(cmd("o", "session_op", session_id="s1", op="read", proc_id="p1", origin="owner"))
    gw.send(cmd("w", "session_open", session_id="s1", origin="admin", workspace={"workspace_id": "prj-" + "0" * 32}))
    gw.send(cmd("p", "session_open", session_id="s1", origin="public_network"))  # serve_public_network is off
    m.cycle()
    assert gw.results["o"]["error"]["message"] == "origin_denied"
    assert gw.results["w"]["error"]["code"] == "failed_precondition"
    assert gw.results["p"]["error"]["message"] == "origin_denied"
    assert r.seen == []
    m.shutdown()


def test_session_runner_errors_pass_only_known_codes(sbx):
    gw, r, make = sbx
    n = make()
    n.cycle()
    r.reply["/v1/sandbox/session/op"] = (404, json.dumps(
        {"ok": False, "error": {"code": "not_found", "message": "the session ended (idle)"}}).encode())
    gw.send(cmd("e1", "session_op", session_id="s1", op="list"))
    n.cycle()
    wait_for(lambda: "e1" in gw.results)
    assert gw.results["e1"]["error"] == {"code": "not_found", "message": "the session ended (idle)"}
    r.reply["/v1/sandbox/session/op"] = (500, json.dumps(
        {"ok": False, "error": {"code": "weird", "message": "x" * 300}}).encode())
    gw.send(cmd("e2", "session_op", session_id="s1", op="list"))
    n.cycle()
    wait_for(lambda: "e2" in gw.results)
    # SECURITY: unknown codes and long texts never pass through (CWE-209).
    assert gw.results["e2"]["error"] == {"code": "internal", "message": "sandbox refused the command"}
    r.reply["/v1/sandbox/session/op"] = (200, b"x" * (sandbox.MAX_SESSION_ANSWER + 10))
    gw.send(cmd("e3", "session_op", session_id="s1", op="list"))
    n.cycle()
    wait_for(lambda: "e3" in gw.results)
    assert gw.results["e3"]["error"] == {"code": "internal", "message": "sandbox answer too large"}
    n.shutdown()


def test_session_open_inputs_are_checked_before_download(sbx):
    gw, r, make = sbx
    n = make()
    n.cycle()
    gw.send(cmd("i1", "session_open", session_id="s1", inputs=[{"path": "a", "sha256": "z", "bytes": 1,
                                                                "file_id": "0" * 32}], input_grant="0" * 64))
    n.cycle()
    assert gw.results["i1"]["error"]["code"] == "invalid_argument"
    assert r.seen == []
    n.shutdown()


WID = "prj-" + "b" * 32
WS_GRANT = "e" * 64
SNAP = {"workspace_id": WID, "max_files": 10, "max_bytes": 1 << 20}


def materialize_body(files):
    """A signed-shape workspace_materialize body for ``files`` = {path: (file_id, data)}."""
    refs = [{"path": p, "sha256": hashlib.sha256(d).hexdigest(), "bytes": len(d), "file_id": f}
            for p, (f, d) in sorted(files.items())]
    return {"workspace_id": WID, "project_id": "p1", "version": 1, "files": refs,
            "total_bytes": sum(r["bytes"] for r in refs), "manifest_sha256": workspace.manifest_digest(refs),
            "grant": WS_GRANT, "origin": "admin"}


def test_workspace_copy_and_snapshot_through_the_node(sbx):
    gw, r, make = sbx
    root = os.path.join(os.path.dirname(r.path), "ws")
    n = make(workspace_root=root, workspace_max_bytes=1 << 20)
    n.cycle()
    assert gw.capabilities["workspace"]["features"] == ["sync_v1", "prune_v1", "delta_v1"]
    assert gw.capabilities["sandbox"]["node_features"] == ["inputs_v1", "sessions_v1", "workspace_v1"]
    gw.files, gw.file_grant = {"1" * 32: b"print(1)\n", "2" * 32: b"hi"}, WS_GRANT
    gw.send(cmd("m1", "workspace_materialize", **materialize_body({"src/a.py": ("1" * 32, b"print(1)\n"),
                                                                   "b.txt": ("2" * 32, b"hi")})))
    n.cycle()
    wait_for(lambda: "m1" in gw.results)
    assert gw.results["m1"]["ok"] is True, gw.results["m1"]
    assert gw.results["m1"]["fetched"] == 2 and "result" not in gw.results["m1"]  # flat, as the Go node sends it
    # SECURITY: the grant travels in its header, not the URL (CWE-598).
    assert sorted(gw.file_requests) == [("1" * 32, WS_GRANT), ("2" * 32, WS_GRANT)]

    gw.send(cmd("r1", "run_job", **job(origin="admin", workspace=SNAP)))
    sent = gw.queue[-1]
    n.cycle()
    wait_for(lambda: "r1" in gw.results)
    assert gw.results["r1"]["ok"] is True
    path, body = r.seen[0]
    assert path == "/v1/sandbox/run" and body["envelope"] == sent  # the signed envelope is unchanged
    assert body["workspace_files"] == [{"path": "b.txt", "data": base64.b64encode(b"hi").decode()},
                                       {"path": "src/a.py", "data": base64.b64encode(b"print(1)\n").decode()}]

    gw.send(cmd("o1", "session_open", session_id="s1", origin="admin", workspace=SNAP))
    n.cycle()
    wait_for(lambda: "o1" in gw.results)
    assert gw.results["o1"]["ok"] is True
    assert [f["path"] for f in r.seen[1][1]["workspace_files"]] == ["b.txt", "src/a.py"]

    # delta_v1: a change in the copy goes back to the gateway with the grant and its path (percent-encoded).
    with open(os.path.join(root, WID, "src", "a.py"), "wb") as f:
        f.write(b"print(2)\n")
    mb = materialize_body({"src/a.py": ("1" * 32, b"print(1)\n"), "b.txt": ("2" * 32, b"hi")})
    gw.send(cmd("x1", "workspace_delta", workspace_id=WID, project_id="p1", version=1,
                manifest_sha256=mb["manifest_sha256"], grant=WS_GRANT, max_changes=10, max_bytes=1 << 20,
                max_file_bytes=1 << 20, origin="admin"))
    n.cycle()
    wait_for(lambda: "x1" in gw.results)
    assert gw.results["x1"]["ok"] is True, gw.results["x1"]
    assert gw.results["x1"]["changes"] == [{"path": "src/a.py", "file_id": "%032x" % 1}]
    assert gw.uploads == [("src/a.py", WS_GRANT, b"print(2)\n")]

    gw.send(cmd("d1", "workspace_drop", workspace_id=WID, origin="admin"))
    n.cycle()
    wait_for(lambda: "d1" in gw.results)
    assert gw.results["d1"]["ok"] is True
    seen = len(r.seen)
    gw.send(cmd("r2", "run_job", **job(job_id="j2", origin="admin", workspace=SNAP)))
    n.cycle()
    wait_for(lambda: "r2" in gw.results)
    assert gw.results["r2"]["error"]["code"] == "not_found"
    assert len(r.seen) == seen  # a missing copy never reaches the runner
    n.shutdown()


def test_workspace_commands_follow_mode_and_origin(sbx):
    gw, r, make = sbx
    d = os.path.dirname(r.path)
    off = make(sandbox_socket="", identity_key_file=os.path.join(d, "k5"))
    off.cycle()
    assert "workspace" not in gw.capabilities  # off by default (NIST CM-7)
    gw.send(cmd("u", "workspace_prune", keep=[], origin="admin"))
    off.cycle()
    wait_for(lambda: "u" in gw.results)
    assert gw.results["u"]["ok"] is False
    off.shutdown()

    n = make(mode="DISABLED", workspace_root=os.path.join(d, "ws1"), identity_key_file=os.path.join(d, "k6"))
    n.cycle()
    gw.send(cmd("x", "workspace_materialize", **materialize_body({"a": ("1" * 32, b"a")})))
    n.cycle()
    assert gw.results["x"]["error"] == {"code": "permission_denied", "message": "disabled"}
    n.shutdown()

    m = make(mode="ADMIN_ONLY", workspace_root=os.path.join(d, "ws2"), identity_key_file=os.path.join(d, "k7"))
    m.cycle()
    body = materialize_body({"a": ("1" * 32, b"a")})
    body["origin"] = "owner"
    gw.send(cmd("y", "workspace_materialize", **body))
    gw.send(cmd("z", "run_job", **job(origin="admin", workspace={"workspace_id": "bad"})))
    m.cycle()
    wait_for(lambda: "y" in gw.results and "z" in gw.results)
    assert gw.results["y"]["error"]["message"] == "origin_denied"
    assert gw.results["z"]["error"]["code"] == "invalid_argument"
    assert gw.file_requests == [] and r.seen == []
    m.shutdown()
