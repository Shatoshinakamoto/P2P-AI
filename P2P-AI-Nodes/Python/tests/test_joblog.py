"""Job log lines on the Python node (p2pnode/joblog.py, NODE-SPEC 12).

Covered: the shared ``job_log`` vectors (which gateway request ids are kept, CWE-117/CWE-113); the lines hold ids and
outcomes only, never content (CWE-532), and a forged newline cannot start a fake line; a real run_inference through
the node writes the accepted and ended lines with the gateway's request id.
"""
import json
import logging
import os
import pathlib
import sys

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
sys.path.insert(0, os.path.dirname(__file__))
from p2pnode import joblog  # noqa: E402

V = json.loads((pathlib.Path(__file__).resolve().parents[2] / "spec" / "vectors.json").read_text())["job_log"]


@pytest.mark.parametrize("c", V["gateway_request_id"])
def test_request_id_vectors(c):
    assert joblog.gateway_request_id(c[0]) == c[1]


def test_lines(caplog):
    caplog.set_level(logging.INFO, logger="p2pnode")
    joblog.accepted("j1", {"gateway_request_id": "req-0123456789abcdef", "messages": "SECRET PROMPT"})
    joblog.accepted("j2\nFAKE", {"gateway_request_id": "bad id\n"})
    joblog.ended("j1", {"type": "completed", "tokens": 3})
    joblog.ended("j2", {"type": "error", "error": {"code": "resource_exhausted\nX", "message": "SECRET"}})
    joblog.ended("j3", {"type": "error"})
    assert [r.getMessage() for r in caplog.records] == [
        "job j1 accepted (gateway request req-0123456789abcdef)",
        "job j2FAKE accepted (gateway request -)",
        "job j1 ended: completed",
        "job j2 ended: error resource_exhaustedX",
        "job j3 ended: error unknown",
    ]
    assert "SECRET" not in caplog.text


def test_node_logs_a_run(tmp_path, caplog):
    from mocks import MockGateway, MockOllama, wait_for
    from p2pnode import config
    from p2pnode.node import Node
    caplog.set_level(logging.INFO, logger="p2pnode")
    gw, ol, n = MockGateway(), MockOllama({"llama3.2:1b": "1" * 64}), None
    try:
        n = Node(config.parse(json.dumps({
            "node_name": "t", "gateway_url": gw.url, "gateway_id": "gw-1", "gateway_public_key_hex": gw.pub.hex(),
            "identity_key_file": str(tmp_path / "k"), "ollama_url": ol.url, "status_listen": "",
            "hardware": {"cpu_cores": 4, "ram_gb": 16, "gpus": []}, "max_cpu_util_pct": 100,
            "max_ram_util_pct": 100})))
        n.cycle()
        ol.loaded.add("llama3.2:1b")
        gw.send({"command_id": "c1", "type": "run_inference", "run_inference": {
            "job_id": "jx", "model_digest": "1" * 64, "prompt": "SECRET PROMPT", "options": {"max_tokens": 4},
            "gateway_request_id": "req-00112233aabbccdd"}})
        n.cycle()
        assert wait_for(lambda: "c1" in gw.results)
        assert wait_for(lambda: any("job jx ended:" in r.getMessage() for r in caplog.records), timeout=10)
        msgs = [r.getMessage() for r in caplog.records]
        assert gw.results["c1"]["ok"] is True, gw.results["c1"]
        assert "job jx accepted (gateway request req-00112233aabbccdd)" in msgs
        assert "SECRET PROMPT" not in caplog.text
    finally:
        if n is not None:
            n.shutdown()
        gw.close()
        ol.close()
