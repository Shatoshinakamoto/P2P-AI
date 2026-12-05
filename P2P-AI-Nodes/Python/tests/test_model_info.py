"""The model_info command (p2pnode/model_info.py, NODE-SPEC 3.2 "Model metadata"); same cases as the Go node's
model_info_test.go.

The record holds only the allow-list (no modelfile, template, licence or tokenizer data); model_info is refused
exactly like run_inference by the policy; a bad request_id, a backend error and hostile backend values are handled;
the capabilities list the feature.
"""
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).parent))
sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
from mocks import wait_for  # noqa: E402
from p2pnode import model_info  # noqa: E402
from test_integration import D1, D2, cmd, env  # noqa: E402,F401

import pytest  # noqa: E402


def info_cmd(i, **body):
    body.setdefault("request_id", "mi_" + i)
    body.setdefault("model_digest", D1)
    return cmd(i, "model_info", **body)


@pytest.fixture
def ready(env):
    gw, ol, n = env
    ol.loaded.add("llama3.2:1b")
    n.cycle()
    return gw, ol, n


def test_record(ready):
    gw, ol, n = ready
    assert "model_info_v1" in gw.capabilities["features"]
    assert gw.capabilities["engines"] == [{"kind": "ollama"}]  # NR-9: only the lane this node serves
    gw.send(info_cmd("i1"))
    n.cycle()
    assert wait_for(lambda: "i1" in gw.results)
    r = gw.results["i1"]
    assert r["ok"], r
    mi = r["model_info"]
    assert mi["details"] == {"format": "gguf", "family": "llama", "families": ["llama"], "parameter_size": "1.2B",
                             "quantization_level": "Q8_0"}
    assert mi["model_info"] == {"general.architecture": "llama", "general.parameter_count": 1235814432,
                                "llama.context_length": 131072, "llama.embedding_length": 2048}
    assert mi["capabilities"] == ["completion", "tools"]
    assert set(mi) == {"details", "model_info", "capabilities"}
    assert [b for p, b in ol.requests if p == "/api/show"][-1] == {"model": "llama3.2:1b"}


@pytest.mark.parametrize("cid,body,code", [
    ("bad-id", {"request_id": "has space"}, "invalid_argument"),
    ("not-loaded", {"model_digest": D2}, "permission_denied"),
    ("not-allowed", {"model_digest": "f" * 64}, "permission_denied"),
    ("public-net", {"origin": "public_network"}, "permission_denied"),
])
def test_refusals(ready, cid, body, code):
    gw, ol, n = ready
    gw.send(info_cmd(cid, **body))
    n.cycle()
    assert wait_for(lambda: cid in gw.results)
    r = gw.results[cid]
    assert not r["ok"] and r["error"]["code"] == code, r


def test_backend_error(ready):
    gw, ol, n = ready
    ol.show_status = 500
    gw.send(info_cmd("down"))
    n.cycle()
    assert wait_for(lambda: "down" in gw.results)
    r = gw.results["down"]
    assert not r["ok"] and r["error"] == {"code": "unavailable", "message": "backend unavailable"}
    assert wait_for(lambda: n.model_info_slots.acquire(blocking=False))  # the slot was freed
    n.model_info_slots.release()


def test_reduce_hostile():
    big = {"a%02d.context_length" % i: i for i in range(40)}
    out = model_info.reduce({
        "details": {"format": "GGUF\n", "family": "a" * 33, "parameter_size": "1e9", "families": "llama"},
        "model_info": big, "capabilities": ["vision", "vision", 3, "Tools"]})
    assert out["details"] == {}
    assert len(out["model_info"]) == model_info.MAX_ENTRIES
    assert out["capabilities"] == ["vision"]
    half = model_info.reduce({"model_info": {"llama.context_length": 1.5, "llama.block_count": -1, "x.vocab_size": True}})
    assert half["model_info"] == {}
    for v in (None, "x", [], 3):
        assert model_info.reduce(v) == {"details": {}, "model_info": {}, "capabilities": []}
