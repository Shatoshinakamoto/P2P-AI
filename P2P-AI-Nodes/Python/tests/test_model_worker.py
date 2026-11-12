"""Model commands on the model worker (NODE-SPEC 3.2 "Model commands"; same cases as the Go node's modelwork_test.go).

load_model and unload_model run off the heartbeat loop: heartbeats go on during a long pull, the queue is bounded
(CWE-770), and shutdown stops a running pull at its next progress line with unavailable / shutting down.
"""
import pathlib
import sys
import time

sys.path.insert(0, str(pathlib.Path(__file__).parent))
sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
from mocks import MockGateway, MockOllama, wait_for  # noqa: E402
from p2pnode import node as node_mod  # noqa: E402
from test_integration import D1, PD, _pull_node, cmd  # noqa: E402

import pytest  # noqa: E402


@pytest.fixture
def pulling(tmp_path):
    gw, ol = MockGateway(), MockOllama({"llama3.2:1b": D1})
    n = _pull_node(tmp_path, ol, gw, max_model_disk_gb=100)
    yield gw, ol, n
    n.shutdown()
    n.wait_model_idle(5)
    gw.close()
    ol.close()


def slow_pull(ol, lines):
    """The mock's next pull streams ``lines`` progress lines 50 ms apart, then succeeds."""
    ol.pull_events = [{"status": "pulling manifest"}] + [
        {"status": "pulling", "digest": "sha256:" + "a" * 64, "total": 1000, "completed": i} for i in range(lines)
    ] + [{"status": "success"}]
    ol.pull_size, ol.pull_delay = 1000, 0.05


def pull_cmd(i):
    return cmd(i, "load_model", model={"name": "llama3.1:8b", "digest": PD})


def test_heartbeats_continue_during_pull(pulling):
    gw, ol, n = pulling
    slow_pull(ol, 30)  # about 1.5 s
    n.cycle()
    gw.send(pull_cmd("p"))
    start = time.monotonic()
    n.cycle()
    assert time.monotonic() - start < 1.0  # the cycle did not wait for the download
    before = len(gw.heartbeats)
    for _ in range(3):
        n.cycle()
    assert len(gw.heartbeats) == before + 3 and "p" not in gw.results
    assert n._model_busy.is_set() and n.idle_probe().auto_load_busy  # a model change is real work for idle checks
    assert wait_for(lambda: "p" in gw.results)
    assert gw.results["p"]["ok"] and "llama3.1:8b" in ol.loaded
    assert n.wait_model_idle(5)


def test_model_queue_bounded(pulling):
    gw, ol, n = pulling
    slow_pull(ol, 20)
    n.cycle()
    gw.send(pull_cmd("p"))
    n.cycle()
    assert wait_for(lambda: not n._model_q)  # the worker took "p" off the queue
    ids = ["u%d" % i for i in range(node_mod.MAX_MODEL_QUEUE + 1)]
    for i in ids:
        gw.send(cmd(i, "unload_model", digest=D1))
    n.cycle()
    assert gw.results[ids[-1]]["error"] == {"code": "resource_exhausted", "message": "model queue full"}
    assert n.wait_model_idle(10)
    assert gw.results["p"]["ok"] and all(i in gw.results for i in ids[:-1])


def test_shutdown_stops_pull(pulling):
    gw, ol, n = pulling
    slow_pull(ol, 200)  # about 10 s if it ran to the end
    n.cycle()
    gw.send(pull_cmd("p"))
    gw.send(cmd("u", "unload_model", digest=D1))
    n.cycle()
    time.sleep(0.2)  # the download is under way
    start = time.monotonic()
    n.shutdown()
    assert n.wait_model_idle(3) and time.monotonic() - start < 2
    for i in ("p", "u"):
        assert gw.results[i]["error"] == {"code": "unavailable", "message": "shutting down"}
    time.sleep(0.2)  # the mock notices the closed stream at its next line
    assert "llama3.1:8b" not in ol.installed and "llama3.1:8b" not in ol.loaded


def test_enqueue_after_shutdown(pulling):
    gw, _, n = pulling
    n.cycle()
    n.shutdown()
    n.enqueue_model(pull_cmd("late"))
    assert gw.results["late"]["error"]["code"] == "unavailable" and not n._model_busy.is_set()


def test_reconcile_does_not_wait_for_a_pull(pulling):
    """Over the model cap while a pull holds the model lock: reconcile skips this round instead of blocking."""
    gw, ol, n = pulling
    n.cfg["max_loaded_models"] = 0
    ol.loaded.add("llama3.2:1b")
    with n.model_lock:
        start = time.monotonic()
        n.reconcile()
        assert time.monotonic() - start < 0.5 and ol.loaded == {"llama3.2:1b"}
    n.reconcile()
    assert not ol.loaded
