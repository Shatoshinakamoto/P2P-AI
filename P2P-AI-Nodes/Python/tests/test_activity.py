"""Tests of the activity list (p2pnode/activity.py, NODE-SPEC 9.1).

* The shared cross-language cases in spec/vectors.json ``activity`` (the Go node runs the same ones): string cleaning
  and cutting (CWE-117, CWE-400), outcome sorting, the metadata kept per command type (CWE-200) and the limit rule.
* The ring: order, bounded size, bounded waiting set, ignored unknown results.
* The real node against the mock gateway: every verified command is recorded with its outcome, an unverified envelope
  only as "unverified", no prompt or argument other than the tool path is kept, and the loopback status server serves
  GET /activity and refuses other methods.
"""
import json
import pathlib
import socket
import sys
import urllib.error
import urllib.parse
import urllib.request

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).parent))
sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
from mocks import MockGateway, MockOllama  # noqa: E402
from p2pnode import activity, config  # noqa: E402
from p2pnode.node import Node  # noqa: E402

V = json.loads((pathlib.Path(__file__).parents[2] / "spec" / "vectors.json").read_text())["activity"]


@pytest.mark.parametrize("c", V["text"])
def test_text_vectors(c):
    assert activity.clean_text(c["in"], c["n"]) == c["out"]


@pytest.mark.parametrize("c", V["outcome"])
def test_outcome_vectors(c):
    assert activity.outcome_of(c["ok"], c["code"]) == (c["outcome"], c["code_out"])


@pytest.mark.parametrize("c", V["begin"])
def test_begin_vectors(c):
    a = activity.Activity()
    a.begin("c", c["type"], c["body"])
    a.end("c", True, "")
    (e,), total = a.list(1)
    assert total == 1 and e["outcome"] == "ok" and isinstance(e["time"], int) and isinstance(e["ms"], int)
    kept = {k: e[k] for k in ("command", "tool", "path", "workspace", "model") if k in e}
    assert kept == c["entry"]
    # SECURITY: nothing beyond the listed metadata (CWE-200).
    assert set(e) <= {"time", "command", "tool", "path", "workspace", "model", "outcome", "code", "ms"}


@pytest.mark.parametrize("c", V["limit"])
def test_limit_vectors(c):
    a = activity.Activity()
    for i in range(600):
        a.begin(str(i), "health_check", None)
        a.end(str(i), True, "")
    # q is the decoded value, so it is percent-encoded here ("+" in a raw query string would mean a space).
    q = "" if c["q"] is None else urllib.parse.urlencode({"limit": c["q"]})
    got, total = a.list(activity.parse_limit(q))
    assert len(got) == c["count"] and total == 600


def test_limit_parse_rejects_odd_input():
    for q in ("limit=%C2%B2", "limit=1e3", "limit=0x10", "limit=--3", "limit=%207%20", "x=1", "limit=" + "9" * 5000):
        assert activity.parse_limit(q) == activity.DEFAULT_LIMIT
    assert activity.parse_limit("limit=7&limit=9") == 7


def test_ring_order_outcomes_and_bounds():
    a = activity.Activity()
    a.begin("c1", "health_check", None)
    a.end("c1", True, None)
    a.begin("c2", "run_inference", {})
    a.end("c2", False, "resource_exhausted")
    a.begin("c3", "run_inference", {})
    a.end("c3", False, "internal")
    a.begin("c4", "run_job", {})
    a.settle("c4")
    a.end("nobody-began-this", True, None)  # ignored
    a.begin("", "health_check", None)        # no id: ignored
    got, total = a.list(10)
    assert total == 4 and [e["outcome"] for e in got] == ["forwarded", "failed", "refused", "ok"]
    assert got[1]["code"] == "internal" and "code" not in got[3]
    # Bounded waiting set: the oldest command without a result falls out as "forwarded" (CWE-400).
    b = activity.Activity()
    for i in range(activity.WAIT + 5):
        b.begin(f"w{i}", "run_job", {})
    got, total = b.list(500)
    assert total == 5 and [e["outcome"] for e in got] == ["forwarded"] * 5
    # Bounded ring.
    c = activity.Activity()
    for i in range(activity.CAP + 50):
        c.refused("unverified", "unauthenticated")
    got, total = c.list(500)
    assert len(got) == activity.CAP and total == activity.CAP + 50


def _free_port():
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    return port


@pytest.fixture
def env(tmp_path):
    gw = MockGateway()
    ol = MockOllama({"llama3.2:1b": "1" * 64})
    port = _free_port()
    cfg = config.parse(json.dumps({
        "node_name": "t", "gateway_url": gw.url, "gateway_id": "gw-1", "gateway_public_key_hex": gw.pub.hex(),
        "identity_key_file": str(tmp_path / "k"), "ollama_url": ol.url, "status_listen": f"127.0.0.1:{port}",
        "hardware": {"cpu_cores": 4, "ram_gb": 16, "gpus": []},
        "max_cpu_util_pct": 100, "max_ram_util_pct": 100}))
    node = Node(cfg)
    node.start_status_server()
    yield gw, node, f"http://127.0.0.1:{port}"
    node.httpd.shutdown()
    node.shutdown()
    gw.close()
    ol.close()


def test_node_records_commands_and_serves_activity(env):
    gw, n, base = env
    n.cycle()
    from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
    gw.send({"command_id": "ok1", "type": "health_check", "health_check": {}})
    gw.send({"command_id": "bad", "type": "health_check", "health_check": {}}, key=Ed25519PrivateKey.generate())
    gw.send({"command_id": "sh", "type": "exec_shell", "exec_shell": {"cmd": "SECRET-ARG"}})
    gw.send({"command_id": "inf", "type": "run_inference",
             "run_inference": {"job_id": "j1", "model_digest": "9" * 64, "prompt": "SECRET-PROMPT"}})
    n.cycle()
    with urllib.request.urlopen(base + "/activity?limit=10", timeout=5) as r:
        assert r.status == 200 and r.headers["Content-Type"] == "application/json"
        doc = json.loads(r.read())
    raw = json.dumps(doc)
    # SECURITY: no prompt or other argument reaches the list (CWE-200).
    assert "SECRET" not in raw
    assert doc["object"] == "list" and doc["total"] == 4
    by = {e["command"]: e for e in doc["data"]}
    assert by["health_check"]["outcome"] == "ok"
    assert by["unverified"]["outcome"] == "refused" and by["unverified"]["code"] == "unauthenticated"
    assert by["exec_shell"]["outcome"] == "refused" and by["exec_shell"]["code"] == "invalid_argument"
    assert by["run_inference"]["outcome"] == "refused"
    with urllib.request.urlopen(base + "/activity?limit=1", timeout=5) as r:
        assert len(json.loads(r.read())["data"]) == 1
    # Read-only: other methods answer 405 (NODE-SPEC 9.1).
    req = urllib.request.Request(base + "/activity", data=b"{}", method="POST")
    with pytest.raises(urllib.error.HTTPError) as ei:
        urllib.request.urlopen(req, timeout=5)
    assert ei.value.code == 405
    with pytest.raises(urllib.error.HTTPError) as ei:
        urllib.request.urlopen(base + "/nothing", timeout=5)
    assert ei.value.code == 404
