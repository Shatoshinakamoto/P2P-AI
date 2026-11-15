"""Tests for instant pickup in the Python node (node.py cycle and run, NODE-SPEC 4), the same cases as the Go node's
run_hold_test.go: run asks the gateway to hold each heartbeat (wait_ms) and, when the gateway did, sends the next one
without sleeping; cycle() and --once never ask. Security: a gateway that claims a hold but answers at once with
nothing cannot make the node spin, and a held heartbeat does not delay shutdown (CWE-400, CWE-835).
"""
import json
import pathlib
import sys
import threading
import time

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).parent))
sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
from mocks import MockGateway, MockOllama  # noqa: E402
from p2pnode import config  # noqa: E402
from p2pnode.node import MAX_WAIT_MS, Node, wait_ms  # noqa: E402


class _RecordingEvent(threading.Event):
    """The node's stop event, recording the waits the run loop's own thread asks for (its sleeps)."""

    def __init__(self, thread_name):
        super().__init__()
        self.thread_name, self.sleeps, self._lock = thread_name, [], threading.Lock()

    def wait(self, timeout=None):
        if threading.current_thread().name == self.thread_name and timeout is not None:
            with self._lock:
                self.sleeps.append(timeout)
        return super().wait(timeout)


@pytest.fixture
def env(tmp_path):
    gw = MockGateway()
    ol = MockOllama({"llama3.2:1b": "1" * 64})
    cfg = config.parse(json.dumps({
        "node_name": "t", "gateway_url": gw.url, "gateway_id": "gw-1", "gateway_public_key_hex": gw.pub.hex(),
        "identity_key_file": str(tmp_path / "k"), "ollama_url": ol.url, "status_listen": "",
        "hardware": {"cpu_cores": 4, "ram_gb": 16, "gpus": []}, "max_cpu_util_pct": 100, "max_ram_util_pct": 100}))
    node = Node(cfg)
    node.stop = _RecordingEvent("node-run")
    yield gw, node
    node.shutdown()
    gw.close()
    ol.close()


def _run_until(gw, n, enough, limit_s=10.0):
    """Run n.run() in a thread named node-run until enough(heartbeats) is true, then shut the node down."""
    out = []
    t = threading.Thread(target=lambda: out.append(n.run()), name="node-run", daemon=True)
    t.start()
    deadline = time.monotonic() + limit_s
    while not enough(len(gw.heartbeats)):
        assert time.monotonic() < deadline, "only %d heartbeats in %.0f s" % (len(gw.heartbeats), limit_s)
        time.sleep(0.005)
    n.shutdown()
    t.join(5)
    assert not t.is_alive() and out == [0], "run did not return after shutdown"
    return list(n.stop.sleeps)


def test_run_asks_for_hold_and_skips_the_sleep(env):
    gw, n = env
    n.cfg["heartbeat_interval_s"] = 0.2
    gw.hold, gw.hold_delay = True, 0.15  # at least half the interval: a real hold
    sleeps = _run_until(gw, n, lambda hb: hb >= 4)
    assert all(b.get("wait_ms") == 200 for b in gw.heartbeats), [b.get("wait_ms") for b in gw.heartbeats]
    assert sleeps == [], "the node slept %r between held heartbeats" % sleeps


def test_run_sleeps_when_the_gateway_does_not_hold(env):
    gw, n = env
    n.cfg["heartbeat_interval_s"] = 0.2  # an old gateway: wait_ms is ignored and no held comes back
    sleeps = _run_until(gw, n, lambda hb: hb >= 3)
    assert len(sleeps) >= 2, sleeps
    assert all(0 <= s <= 0.2 for s in sleeps), sleeps


def test_run_does_not_spin_on_an_early_held_answer(env):
    gw, n = env
    n.cfg["heartbeat_interval_s"] = 0.2
    gw.hold = True  # held: true at once, with no command: not a real hold
    start = time.monotonic()
    sleeps = _run_until(gw, n, lambda hb: hb >= 3)
    assert sleeps, "the node never slept on an early held answer"
    # Three heartbeats with a sleep of the rest of the interval between them take at least about two intervals.
    assert time.monotonic() - start >= 0.3


def test_shutdown_cuts_a_held_heartbeat_short(env):
    gw, n = env
    n.cfg["heartbeat_interval_s"] = 5
    gw.hold, gw.hold_delay = True, 5.0
    out = []
    t = threading.Thread(target=lambda: out.append(n.run()), name="node-run", daemon=True)
    t.start()
    deadline = time.monotonic() + 10
    while not gw.heartbeats:
        assert time.monotonic() < deadline
        time.sleep(0.01)
    time.sleep(0.2)  # the heartbeat is now held by the gateway
    started = time.monotonic()
    n.shutdown()
    t.join(5)
    assert not t.is_alive() and out == [0]
    assert time.monotonic() - started < 2.0, "shutdown waited for the held heartbeat"


def test_cycle_and_once_never_ask_for_a_hold(env):
    gw, n = env
    gw.hold, gw.hold_delay = True, 2.0
    n.cycle()
    assert n.run(once=True) == 0
    assert gw.heartbeats and all("wait_ms" not in b for b in gw.heartbeats)


def test_wait_ms():
    assert wait_ms(0.2) == 200
    assert wait_ms(1) == 1000
    assert wait_ms(5) == 5000
    assert wait_ms(30) == MAX_WAIT_MS == 10000
    assert wait_ms(0.0004) == 0


def test_capabilities_report_the_job_limits(env):
    """NODE-SPEC 7: the node's own job limits go to the gateway, which then sends no more work than they allow."""
    gw, n = env
    n.cfg["max_concurrent_jobs"], n.cfg["rate_limit_per_min"] = 3, 90
    n.register()
    assert gw.capabilities["limits"] == {"max_concurrent_jobs": 3, "rate_limit_per_min": 90}
