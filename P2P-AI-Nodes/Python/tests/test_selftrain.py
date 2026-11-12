"""Idle-time self-training in the Python node (ADR-023 slice S2b): p2pnode/selftrain.py and p2pnode/selftrain_eval.py.

What is covered:
- the shared cross-language cases in spec/vectors.json ``self_training`` (the Go node runs the same ones): the config
  block, time windows, every blocking condition of the idle detector and their order, the settling period and the
  daily budget, eval_job body validation, the answer cap, why a running eval stops, the probe interval and the Linux
  power-supply reading;
- the node itself against the mock gateway and mock Ollama: capabilities, heartbeat fields, the refusal gate, every
  precondition of eval_job in its order, a full run with the request the backend receives, one eval at a time,
  preemption by a real inference job, stopping when an idle condition is lost or the model is unloaded, the per-task
  deadline and shutdown;
- the abortable HTTP stream the worker uses to stop a request without waiting for the backend.

Inputs: loopback mocks only, no real model. Host readings a CI runner does not control (load average, power source)
are fixed through the node's ``_probe_hook`` test seam.
SECURITY: these tests pin the fail-closed behaviour: nothing runs unless the operator opted in and the node itself is
idle_ready, nothing loads a model, real work always wins (CWE-400, CWE-636, NIST AC-3).
"""
import datetime
import json
import os
import pathlib
import sys
import threading
import time

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).parent))
sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
from mocks import MockGateway, MockOllama, wait_for  # noqa: E402
from p2pnode import config, httpx, selftrain, selftrain_eval  # noqa: E402
from p2pnode.node import Node  # noqa: E402

V = json.loads((pathlib.Path(__file__).parents[2] / "spec" / "vectors.json").read_text())["self_training"]
D1, D2, D3 = "1" * 64, "2" * 64, "3" * 64
BASE = '{"node_name":"n","gateway_url":"http://x","gateway_id":"g","gateway_public_key_hex":"' + "a" * 64 + '"'


def ids(cases):
    return [c["name"] for c in cases]


# ---------------------------------------------------------------------------------------------------------------
# Shared vectors
# ---------------------------------------------------------------------------------------------------------------
def test_defaults_match_vectors():
    assert selftrain.DEFAULTS == V["defaults"]
    cfg = config.parse(BASE + "}")
    assert cfg["self_training"] == V["defaults"] and cfg["self_training"]["enabled"] is False
    # Enabling with only the switch keeps every default cap.
    cfg = config.parse(BASE + ',"self_training":{"enabled":true}}')
    assert cfg["self_training"] == {**V["defaults"], "enabled": True}


def test_example_config_shows_the_defaults():
    """spec/node.example.json documents the block; it must show exactly the defaults and stay opted out."""
    example = json.loads((pathlib.Path(__file__).parents[2] / "spec" / "node.example.json").read_text())
    assert example["self_training"] == V["defaults"] and example["self_training"]["enabled"] is False


@pytest.mark.parametrize("c", V["config"], ids=ids(V["config"]))
def test_config_vectors(c):
    text = BASE + ',"self_training":' + c["json"] + "}"
    if c["ok"]:
        st = config.parse(text)["self_training"]
        assert set(st) == set(V["defaults"])  # unknown keys never reach the running config
    else:
        with pytest.raises(config.ConfigError):
            config.parse(text)


def test_config_details_of_this_node():
    """Behaviour the shared vectors leave open, pinned for the Python node."""
    st = config.parse(BASE + ',"self_training":null}')["self_training"]
    assert st == V["defaults"]  # null block = absent
    st = config.parse(BASE + ',"self_training":{"idle_after_s":null,"kinds":null,"windows":null}}')["self_training"]
    assert st["idle_after_s"] == 600 and st["kinds"] == [] and st["windows"] == []  # as the Go decoder does
    with pytest.raises(config.ConfigError):
        config.parse(BASE + ',"self_training":{"enabled":true,"kinds":null}}')
    # 600.0 is the same JSON number as 600; it is stored as an int.
    st = config.parse(BASE + ',"self_training":{"idle_after_s":600.0,"preempt_s":5.0}}')["self_training"]
    assert st["idle_after_s"] == 600 and isinstance(st["idle_after_s"], int) and isinstance(st["preempt_s"], int)
    # Python's json module accepts NaN and Infinity; neither is a number in range.
    for bad in ('{"max_gpu_util_pct":NaN}', '{"max_disk_gb":Infinity}', '{"idle_after_s":NaN}'):
        with pytest.raises(config.ConfigError):
            config.parse(BASE + ',"self_training":' + bad + "}")
    # The error names the key, never echoes a secret (there is none in this block).
    with pytest.raises(config.ConfigError, match="self_training.preempt_s"):
        config.parse(BASE + ',"self_training":{"preempt_s":0}}')
    # Two configs never share one defaults list.
    a, b = config.parse(BASE + "}"), config.parse(BASE + "}")
    a["self_training"]["kinds"].append("train")
    assert b["self_training"]["kinds"] == ["eval"] and selftrain.DEFAULTS["kinds"] == ["eval"]


@pytest.mark.parametrize("c", V["windows"], ids=ids(V["windows"]))
def test_window_vectors(c):
    assert selftrain.in_windows(c["windows"], c["minute"]) is c["expect"]


def _cfg(node, st):
    return {**node, "self_training": st}


@pytest.mark.parametrize("c", V["blockers"], ids=ids(V["blockers"]))
def test_blocker_vectors(c):
    assert selftrain.idle_blockers(_cfg(c["node"], c["self_training"]), selftrain.IdleProbe(**c["probe"])) == c["expect"]


@pytest.mark.parametrize("c", V["tracker"], ids=ids(V["tracker"]))
def test_tracker_vectors(c):
    cfg = _cfg({"max_cpu_util_pct": 95, "max_ram_util_pct": 95, "max_temp_c": 85}, c["self_training"])
    start = datetime.datetime.fromisoformat(c["start"])
    tr = selftrain.IdleTracker()
    for i, step in enumerate(c["steps"]):
        now = start + datetime.timedelta(seconds=step["at_s"])
        if "spend_min" in step:
            tr.spend(now.strftime("%Y-%m-%d"), step["spend_min"])
        p = selftrain.IdleProbe(active_jobs=step["active_jobs"], gpu_known=True, on_battery="no", user_input_age_s=10000,
                                user_input_known=True, **selftrain.clock(now, float(step["at_s"])))
        ready, blocked = tr.observe(cfg, p)
        assert (ready, blocked) == (step["ready"], step["blocked_by"]), "step %d" % i
        snap = tr.snapshot()
        assert snap[:2] == (ready, blocked) and snap[2] == pytest.approx(step["minutes_used"]), "step %d" % i


def test_tracker_uses_the_monotonic_clock_for_settling():
    """A wall clock that jumps forward (daylight saving, a time sync) must not make the node ready early."""
    cfg = _cfg({"max_cpu_util_pct": 95, "max_ram_util_pct": 95, "max_temp_c": 85}, {**V["defaults"], "enabled": True})
    tr = selftrain.IdleTracker()
    quiet = dict(gpu_known=True, on_battery="no", user_input_known=False)
    t0 = datetime.datetime(2026, 3, 29, 1, 59, 0)
    assert tr.observe(cfg, selftrain.IdleProbe(**quiet, **selftrain.clock(t0, 100.0))) == (False, ["settling"])
    jumped = t0 + datetime.timedelta(hours=1, seconds=1)  # the wall clock says an hour passed; one second did
    assert tr.observe(cfg, selftrain.IdleProbe(**quiet, **selftrain.clock(jumped, 101.0))) == (False, ["settling"])
    assert tr.observe(cfg, selftrain.IdleProbe(**quiet, **selftrain.clock(jumped, 700.0))) == (True, [])


@pytest.mark.parametrize("c", V["eval_job"], ids=ids(V["eval_job"]))
def test_eval_job_vectors(c):
    parsed = selftrain_eval.parse_eval_job(c["body"])
    assert (parsed is not None) is c["ok"]
    if parsed:
        digest, tasks, max_tok = parsed
        assert digest == c["body"]["model_digest"] and len(tasks) == len(c["body"]["tasks"])
        assert isinstance(max_tok, int) and not isinstance(max_tok, bool) and max_tok == c["body"]["max_tokens"]


def test_eval_job_bodies_that_are_not_objects():
    for body in (None, [], "x", 5, True):
        assert selftrain_eval.parse_eval_job(body) is None
    # An unpaired surrogate (which Python's JSON decoder lets through) is not text a backend can be given.
    body = json.loads('{"model_digest":"' + D1 + '","tasks":[{"id":"a1","prompt":"x\\ud800"}],"max_tokens":8}')
    assert selftrain_eval.parse_eval_job(body) is None


def test_eval_limits_match_vectors():
    lim = V["eval_limits"]
    assert (selftrain_eval.EVAL_MAX_TASKS, selftrain_eval.EVAL_MAX_PROMPT_BYTES, selftrain_eval.EVAL_MAX_TOKENS,
            selftrain_eval.EVAL_MAX_ANSWER_BYTES, selftrain_eval.EVAL_TASK_TIMEOUT_S, selftrain_eval.EVAL_PREEMPT_POLL_S * 1000) == \
        (lim["max_tasks"], lim["max_prompt_bytes"], lim["max_tokens"], lim["max_answer_bytes"], lim["task_timeout_s"],
         lim["preempt_poll_ms"])


@pytest.mark.parametrize("c", V["eval_answer"], ids=ids(V["eval_answer"]))
def test_eval_answer_vectors(c):
    got = selftrain_eval.cap_answer(c["text"])
    assert got == c["expect"] and len(got.encode("utf-8")) <= selftrain_eval.EVAL_MAX_ANSWER_BYTES


def test_eval_answer_drops_an_unpaired_surrogate():
    assert selftrain_eval.cap_answer("ok\ud800") == "ok"


@pytest.mark.parametrize("c", V["eval_stop"], ids=ids(V["eval_stop"]))
def test_eval_stop_vectors(c):
    assert selftrain_eval.stop_reason(c["blockers"]) == c["expect"]


@pytest.mark.parametrize("c", V["eval_probe"], ids=[str(c["preempt_s"]) for c in V["eval_probe"]])
def test_eval_probe_vectors(c):
    assert selftrain_eval.probe_every_s(c["preempt_s"]) * 1000 == c["every_ms"]


@pytest.mark.parametrize("c", V["power_supply"], ids=ids(V["power_supply"]))
def test_power_supply_vectors(c, tmp_path):
    root = tmp_path / "power_supply"
    if c["supplies"] is not None:
        root.mkdir()
        for name, files in c["supplies"].items():
            if files is None:
                (root / name).write_text("not a supply\n")
                continue
            (root / name).mkdir()
            for fname, content in files.items():
                (root / name / fname).write_text(content)
    assert selftrain.linux_on_battery(str(root)) == c["expect"]


def test_host_idle_readings_shape():
    """Whatever the host, the reading is one of the three power states and a non-negative input age."""
    on_battery, age, known = selftrain.host_idle_readings()
    assert on_battery in ("yes", "no", "unknown") and age >= 0 and isinstance(known, bool)
    if sys.platform.startswith("linux"):
        assert known is False  # Linux cannot report user input, so that rule does not apply there


@pytest.mark.skipif(os.name != "nt", reason="Windows power and input APIs")
def test_windows_idle_readings():
    """Windows reports both readings (checked on the PC batch): a power state and the time since the last input."""
    on_battery, age, known = selftrain.host_idle_readings()
    assert on_battery in ("yes", "no", "unknown") and known is True and 0 <= age < 60 * 60 * 24 * 60


def test_gate_and_caps_are_pure():
    off = {"self_training": dict(V["defaults"])}
    on = {"self_training": {**V["defaults"], "enabled": True}}
    both = {"self_training": {**V["defaults"], "enabled": True, "kinds": ["eval", "train"], "windows": ["22:00-07:00"]}}
    assert selftrain.idle_work_allowed(off, "eval_job") == (True, False)
    assert selftrain.idle_work_allowed(off, "train_job") == (True, False)
    assert selftrain.idle_work_allowed(off, "run_inference") == (False, True)
    assert selftrain.idle_work_allowed(off, None) == (False, True) and selftrain.idle_work_allowed(off, ["eval_job"]) == (False, True)
    assert selftrain.idle_work_allowed(on, "eval_job") == (True, True) and selftrain.idle_work_allowed(on, "train_job") == (True, False)
    assert selftrain.idle_work_allowed(both, "train_job") == (True, True)
    # A node that did not opt in reveals nothing but the switch.
    assert selftrain.caps(off) == {"enabled": False}
    assert selftrain.caps(both) == {"enabled": True, "kinds": ["eval", "train"], "windows": ["22:00-07:00"],
                                    "max_minutes_per_day": 180, "max_gpu_util_pct": 10, "preempt_s": 10}


# ---------------------------------------------------------------------------------------------------------------
# The node against the mock gateway and mock Ollama
# ---------------------------------------------------------------------------------------------------------------
@pytest.fixture
def env(tmp_path):
    gw = MockGateway()
    ol = MockOllama({"llama3.2:1b": D1, "llama3.2:3b": D2, "qwen2.5:7b": D3})
    cfg = config.parse(json.dumps({
        "node_name": "t", "gateway_url": gw.url, "gateway_id": "gw-1", "gateway_public_key_hex": gw.pub.hex(),
        "identity_key_file": str(tmp_path / "k"), "ollama_url": ol.url, "status_listen": "",
        "hardware": {"cpu_cores": 4, "ram_gb": 16, "gpus": []}, "max_cpu_util_pct": 100, "max_ram_util_pct": 100}))
    node = Node(cfg)
    yield gw, ol, node
    node.shutdown()
    gw.close()
    ol.close()


def cmd(i, t, **body):
    return {"command_id": i, "type": t, t: body}


def err(r):
    return (r["error"]["code"], r["error"]["message"])


@pytest.fixture
def ev(env):
    """A node opted in for eval jobs with llama3.2:1b loaded and every host reading idle. ``power["battery"]`` lets a
    test unplug the machine while an eval runs."""
    gw, ol, n = env
    power = {"battery": False}
    st = n.cfg["self_training"]
    st["enabled"] = True
    st["idle_after_s"] = 0  # no settling period (the config parser's minimum is 60 s)
    st["allow_gpu_with_loaded_models"] = True  # the mock host reports no GPU figure

    def hook(p):
        p.cpu_util_pct, p.ram_util_pct, p.temp_c, p.user_input_known = 0.0, 0.0, 0.0, False
        p.on_battery = "yes" if power["battery"] else "no"

    n._probe_hook = hook
    ol.loaded.add("llama3.2:1b")
    n.cycle()
    return gw, ol, n, power


def eval_body(digest=D1, max_tokens=32, tasks=(("a1", "What is 2+2?"),)):
    return {"job_id": "ej1", "model_digest": digest, "tasks": [{"id": i, "prompt": p} for i, p in tasks], "max_tokens": max_tokens}


def eval_result(gw, n, cid, body):
    """Send one eval_job and wait for its command_result."""
    gw.send(cmd(cid, "eval_job", **body))
    n.cycle()
    assert wait_for(lambda: cid in gw.results), "no result for %s" % cid
    return gw.results[cid]


def eval_prompts(ol):
    """The non-empty prompts the mock backend received on /api/generate."""
    return [b for path, b in list(ol.requests) if path == "/api/generate" and b.get("prompt") != ""]


def slow_eval(gw, ol, n, cid, tasks):
    """Start an eval whose answers take seconds and wait until the backend is working on the first one."""
    ol.chunk_delay = 0.05
    gw.send(cmd(cid, "eval_job", **eval_body(tasks=tasks, max_tokens=64)))
    n.cycle()
    assert wait_for(lambda: n.evals.busy() and len(eval_prompts(ol)) > 0)


MANY_WORDS = " ".join(["word"] * 120)


def test_disabled_node_reports_nothing_and_refuses_idle_work(env):
    gw, ol, n = env
    n.cycle()
    assert gw.capabilities["self_training"] == {"enabled": False}
    assert "idle_ready" not in gw.heartbeats[-1]["status"] and "idle_blocked_by" not in gw.heartbeats[-1]["status"]
    # Refused before any handler, even with a body that would otherwise be invalid; other commands are untouched.
    gw.send(cmd("st1", "eval_job", job_id="e1"))
    gw.send(cmd("st2", "train_job", job_id="t1"))
    gw.send(cmd("st3", "eval_job", **eval_body()))
    gw.send(cmd("hc", "health_check"))
    n.cycle()
    for cid in ("st1", "st2", "st3"):
        assert gw.results[cid]["ok"] is False and err(gw.results[cid]) == ("permission_denied", "self_training_disabled")
    assert gw.results["hc"]["ok"] is True and gw.results["hc"]["capabilities"]["self_training"] == {"enabled": False}
    assert eval_prompts(ol) == []
    assert n.status()["self_training"] == {"enabled": False, "idle_ready": False, "idle_blocked_by": [], "minutes_used_today": 0.0}


def test_enabled_node_reports_caps_heartbeat_and_status(env):
    gw, ol, n = env
    n.cfg["self_training"]["enabled"] = True
    n._probe_hook = lambda p: setattr(p, "on_battery", "no")
    n.cycle()
    assert gw.capabilities["self_training"] == {"enabled": True, "kinds": ["eval"], "windows": [], "max_minutes_per_day": 180,
                                                "max_gpu_util_pct": 10, "preempt_s": 10}
    hb = gw.heartbeats[-1]["status"]
    # A node that just started cannot be ready yet: the conditions must hold for idle_after_s first.
    assert hb["idle_ready"] is False and hb["idle_blocked_by"]
    assert all(isinstance(b, str) and b and " " not in b and "\n" not in b for b in hb["idle_blocked_by"])  # fixed tokens
    st = n.status()["self_training"]
    assert st["enabled"] is True and st["idle_ready"] is False and st["idle_blocked_by"] == hb["idle_blocked_by"]
    # Opted in for eval only: train_job is still refused; eval_job passes the gate and is then judged on its body.
    gw.send(cmd("t", "train_job", job_id="t2"))
    gw.send(cmd("e", "eval_job", job_id="e2"))
    n.cycle()
    assert err(gw.results["t"]) == ("permission_denied", "self_training_disabled")
    assert err(gw.results["e"]) == ("invalid_argument", "invalid eval_job")
    # Opted in for train as well: there is no handler, so the command ends as an unknown operation, not as work.
    n.cfg["self_training"]["kinds"] = ["eval", "train"]
    gw.send(cmd("t2", "train_job", job_id="t3"))
    n.cycle()
    assert gw.results["t2"]["ok"] is False and err(gw.results["t2"]) == ("invalid_argument", "unknown_op")


def test_public_network_gate_comes_before_the_idle_gate(ev):
    gw, ol, n, _ = ev
    r = eval_result(gw, n, "pn", {**eval_body(), "origin": "public_network"})
    assert err(r) == ("permission_denied", "origin_denied") and eval_prompts(ol) == []


def test_eval_job_invalid_body_never_reaches_the_backend(ev):
    """Every invalid body of the shared vectors, sent as a real signed command to an idle, opted-in node."""
    gw, ol, n, _ = ev
    bad = [c for c in V["eval_job"] if not c["ok"]]
    assert len(bad) >= 30
    for i, c in enumerate(bad):
        r = eval_result(gw, n, "bad%d" % i, c["body"])
        assert r["ok"] is False and err(r) == ("invalid_argument", "invalid eval_job"), c["name"]
    assert eval_prompts(ol) == [] and not n.evals.busy()


def test_eval_job_at_the_limits_runs(ev):
    gw, ol, n, _ = ev
    tasks = [("t" + "x" * (i + 1), "p") for i in range(selftrain_eval.EVAL_MAX_TASKS)]
    tasks[0] = (tasks[0][0], "p" * selftrain_eval.EVAL_MAX_PROMPT_BYTES)
    r = eval_result(gw, n, "limits", eval_body(tasks=tasks, max_tokens=selftrain_eval.EVAL_MAX_TOKENS))
    assert r["ok"] is True and len(r["eval"]["outputs"]) == 16


def test_eval_job_preconditions_in_order(ev):
    gw, ol, n, _ = ev
    # A digest the node does not hold; the gateway's idea of a name is never used.
    assert err(eval_result(gw, n, "p1", eval_body(digest="9" * 64))) == ("not_found", "model not found")
    # Installed but not loaded: an eval never loads a model.
    assert err(eval_result(gw, n, "p2", eval_body(digest=D2))) == ("failed_precondition", "model_not_loaded")
    # allowed_models still applies to idle work (and is checked before "loaded").
    n.cfg["allowed_models"] = ["qwen2.5:7b"]
    assert err(eval_result(gw, n, "p3", eval_body())) == ("permission_denied", "model_not_allowed")
    assert err(eval_result(gw, n, "p3b", eval_body(digest=D2))) == ("permission_denied", "model_not_allowed")
    n.cfg["allowed_models"] = []
    # A node in mode DISABLED does no work at all (checked before the model is even looked up).
    mode, n.cfg["mode"] = n.cfg["mode"], "DISABLED"
    assert err(eval_result(gw, n, "p4", eval_body(digest="9" * 64))) == ("permission_denied", "disabled")
    n.cfg["mode"] = mode
    # Not idle long enough: the gateway asked too early (settling).
    n.cfg["self_training"]["idle_after_s"] = 600
    assert err(eval_result(gw, n, "p5", eval_body())) == ("resource_exhausted", "not_idle")
    n.cfg["self_training"]["idle_after_s"] = 0
    # The day's minute budget is spent.
    n.idle.spend(datetime.datetime.now().strftime("%Y-%m-%d"), n.cfg["self_training"]["max_minutes_per_day"])
    assert err(eval_result(gw, n, "p6", eval_body())) == ("resource_exhausted", "not_idle")
    assert eval_prompts(ol) == [], "a refused eval_job must never reach the backend"
    assert ol.loaded == {"llama3.2:1b"}, "an eval must not load or unload a model"


def test_eval_job_backend_down_is_unavailable(ev):
    gw, ol, n, _ = ev

    def boom():
        raise OSError("down")

    n.ollama.tags = boom
    assert err(eval_result(gw, n, "down", eval_body())) == ("unavailable", "backend unavailable")


def test_eval_job_runs_and_returns_answers(ev):
    gw, ol, n, _ = ev
    r = eval_result(gw, n, "e1", eval_body(max_tokens=64, tasks=(("arith_1", "What is 2+2?"), ("str_1", "Reverse abc"))))
    assert r["ok"] is True and "error" not in r
    e = r["eval"]
    assert e["model_digest"] == D1 and e["outputs"] == [{"id": "arith_1", "text": "echo:What is 2+2?"},
                                                         {"id": "str_1", "text": "echo:Reverse abc"}]
    assert isinstance(e["duration_ms"], int) and e["duration_ms"] >= 0 and set(e) == {"model_digest", "outputs", "duration_ms"}
    # What the backend was asked: the node's own model name, fixed sampling, a token cap, and keep_alive -1 so the
    # eval does not change how long the model stays loaded.
    reqs = eval_prompts(ol)
    assert len(reqs) == 2
    for b in reqs:
        assert b["model"] == "llama3.2:1b" and b["keep_alive"] == -1 and b["stream"] is True
        assert b["options"] == {"num_predict": 64, "temperature": 0.0, "seed": 42}
        assert set(b) == {"model", "prompt", "stream", "keep_alive", "options"}  # no tools, no files, no format
    # The time spent is booked against the daily budget, and the worker slot is free again.
    assert wait_for(lambda: not n.evals.busy())
    assert n.idle.snapshot()[2] > 0


def test_eval_job_answer_is_capped(ev):
    gw, ol, n, _ = ev
    # The mock echoes the prompt: about 900 bytes of two-byte characters come back, far over the 400-byte cap.
    r = eval_result(gw, n, "cap", eval_body(max_tokens=256, tasks=(("long_1", ("é " * 300).strip()),)))
    assert r["ok"] is True
    text = r["eval"]["outputs"][0]["text"]
    size = len(text.encode("utf-8"))  # raises if the cut left half a character
    assert selftrain_eval.EVAL_MAX_ANSWER_BYTES - 4 <= size <= selftrain_eval.EVAL_MAX_ANSWER_BYTES


def test_eval_job_does_not_log_prompts_or_answers(ev, caplog):
    gw, ol, n, _ = ev
    with caplog.at_level("INFO", logger="p2pnode"):
        r = eval_result(gw, n, "log", eval_body(tasks=(("a1", "SECRETPROMPT"),)))
        assert wait_for(lambda: not n.evals.busy())
    assert r["ok"] is True
    text = "\n".join(rec.getMessage() for rec in caplog.records)
    assert "self-training: eval of 'llama3.2:1b' started (1 tasks)" in text and "completed" in text
    assert "SECRETPROMPT" not in text  # CWE-532: neither the prompt nor the answer (the mock echoes it) is logged


def test_eval_job_one_at_a_time_and_preempted_by_real_work(ev):
    gw, ol, n, _ = ev
    slow_eval(gw, ol, n, "slow", (("a1", MANY_WORDS),))
    # A second eval is refused while the first runs.
    assert err(eval_result(gw, n, "second", eval_body(tasks=(("a1", "hi"),)))) == ("resource_exhausted", "busy")
    # The heartbeat says why the node is not idle: its own idle job.
    hb = gw.heartbeats[-1]["status"]
    assert hb["idle_ready"] is False and hb["idle_blocked_by"] == ["idle_work"]
    # Real work arrives: the eval yields at once and the inference job runs.
    started = time.monotonic()
    gw.send(cmd("real", "run_inference", job_id="jr", model_digest=D1, prompt=("w " * 30).strip()))
    n.cycle()
    assert wait_for(lambda: "slow" in gw.results)
    assert gw.results["slow"]["ok"] is False and err(gw.results["slow"]) == ("aborted", "preempted")
    assert time.monotonic() - started < 3
    assert wait_for(lambda: any(e.get("type") == "completed" for e in gw.events.get("jr", [])))
    assert wait_for(lambda: not n.evals.busy())
    assert n.idle.snapshot()[2] > 0, "a preempted eval still counts against the daily budget"
    # Only the first prompt was ever sent for the eval (plus the real job's prompt).
    assert [b["prompt"] for b in eval_prompts(ol)] == [MANY_WORDS, ("w " * 30).strip()]


def test_eval_job_stops_when_an_idle_condition_is_lost(ev):
    gw, ol, n, power = ev
    n.cfg["self_training"]["preempt_s"] = 1  # a full idle probe every 0.5 s
    slow_eval(gw, ol, n, "slow", (("a1", MANY_WORDS),))
    power["battery"] = True  # the laptop is unplugged while the eval runs
    started = time.monotonic()
    assert wait_for(lambda: "slow" in gw.results)
    assert gw.results["slow"]["ok"] is False and err(gw.results["slow"]) == ("aborted", "idle_lost")
    assert time.monotonic() - started < 3, "stopping must fit preempt_s"


def test_eval_job_does_not_stop_for_its_own_load(ev):
    gw, ol, n, _ = ev
    n.cfg["self_training"]["preempt_s"] = 1
    hook = n._probe_hook

    def busy_cpu(p):
        hook(p)
        if n.evals.busy():
            p.cpu_util_pct = 100.0  # the eval itself keeps the processor busy

    n._probe_hook = busy_cpu
    ol.chunk_delay = 0.05
    r = eval_result(gw, n, "own", eval_body(tasks=(("a1", " ".join(["w"] * 30)),)))  # about 1.5 s: three full probes
    assert r["ok"] is True, r


def test_eval_job_stops_when_the_model_is_unloaded(ev):
    gw, ol, n, _ = ev
    slow_eval(gw, ol, n, "slow", (("a1", "one two three four five six"), ("a2", "second task")))
    ol.loaded.discard("llama3.2:1b")  # an operator, unload_model or memory pressure, while the first task runs
    assert wait_for(lambda: "slow" in gw.results)
    assert gw.results["slow"]["ok"] is False and err(gw.results["slow"]) == ("aborted", "model_unloaded")
    # SECURITY: the second prompt was never sent; sending it would have made the backend load the model again.
    assert len(eval_prompts(ol)) == 1


def test_eval_job_task_deadline(ev, monkeypatch):
    gw, ol, n, _ = ev
    monkeypatch.setattr(selftrain_eval, "EVAL_TASK_TIMEOUT_S", 0.2)
    ol.hang = 3.0  # the backend accepts the request and never answers
    started = time.monotonic()
    r = eval_result(gw, n, "hang", eval_body(tasks=(("a1", "hello"),)))
    assert r["ok"] is False and err(r) == ("unavailable", "backend unavailable")
    assert time.monotonic() - started < 2.5, "the deadline must not wait for the backend"
    assert wait_for(lambda: not n.evals.busy())


def test_eval_job_backend_error_is_unavailable(ev):
    gw, ol, n, _ = ev

    class Broken:
        def abort(self):
            pass

        def __iter__(self):
            raise httpx.HttpError(500)
            yield  # pragma: no cover

    n.ollama.generate_stream = lambda *a: Broken()
    assert err(eval_result(gw, n, "e500", eval_body())) == ("unavailable", "backend unavailable")
    assert wait_for(lambda: not n.evals.busy())


def test_eval_job_stops_reading_a_backend_that_ignores_the_token_cap(ev):
    gw, ol, n, _ = ev
    seen = {"n": 0}

    class Endless:
        def abort(self):
            pass

        def __iter__(self):
            while True:
                seen["n"] += 1
                yield {"response": "x" * 100, "done": False}

    n.ollama.generate_stream = lambda *a: Endless()
    r = eval_result(gw, n, "endless", eval_body())
    assert r["ok"] is True and r["eval"]["outputs"][0]["text"] == "x" * 400
    assert seen["n"] == 32  # 8 x 400 bytes, then the node stops reading


def test_eval_job_ends_on_shutdown(ev):
    gw, ol, n, _ = ev
    ol.hang = 4.0
    gw.send(cmd("sd", "eval_job", **eval_body(tasks=(("a1", "hello"),))))
    n.cycle()
    assert wait_for(lambda: n.evals.busy() and len(eval_prompts(ol)) > 0)
    started = time.monotonic()
    n.shutdown()
    assert n._drain() is True
    assert not n.evals.busy() and time.monotonic() - started < 3, "the idle worker must not hold shutdown"
    assert err(gw.results["sd"]) == ("aborted", "shutdown")


# ---------------------------------------------------------------------------------------------------------------
# The abortable stream
# ---------------------------------------------------------------------------------------------------------------
def _stream(ol, prompt="a b c"):
    return httpx.AbortableStream(httpx.Http(ol.url, timeout=30, addr_policy=False), "POST", "/api/generate",
                                 {"model": "m", "prompt": prompt, "stream": True})


def test_abortable_stream_reads_every_line(env):
    _, ol, _ = env
    lines = list(_stream(ol))
    assert [ln["response"] for ln in lines] == ["echo:a ", "b ", "c ", ""] and lines[-1]["done"] is True


def test_abortable_stream_abort_before_start_and_after_end(env):
    _, ol, _ = env
    s = _stream(ol)
    s.abort()
    assert list(s) == [] and ol.requests == []  # nothing was sent
    s = _stream(ol)
    assert len(list(s)) == 4
    s.abort()
    s.abort()  # harmless once the request is over


def test_abortable_stream_abort_while_the_backend_is_silent(env):
    _, ol, _ = env
    ol.hang = 5.0
    s = _stream(ol)
    out, failed = [], []

    def read():
        try:
            out.extend(s)
        except Exception as e:  # a connection error is as good as an early end
            failed.append(e)

    t = threading.Thread(target=read, daemon=True)
    t.start()
    assert wait_for(lambda: len(ol.requests) == 1)
    started = time.monotonic()
    s.abort()
    t.join(3)
    assert not t.is_alive() and time.monotonic() - started < 2, "abort must not wait for the backend"
    assert out == []


class _DeafAbortStream(httpx.AbortableStream):
    """An abort that only sets the flag and leaves the socket alone: the reader is not woken, as on Windows, where
    shutting a socket down does not wake a thread blocked in recv(). On Linux the real abort would hide the poll."""

    def abort(self):
        with self._lock:
            self._aborted = True


def test_abortable_stream_abort_is_seen_without_a_wake(env):
    # SECURITY: stopping idle work must not depend on the platform waking the read (NODE-SPEC 3.2, CWE-400).
    _, ol, _ = env
    ol.hang = 5.0
    s = _DeafAbortStream(httpx.Http(ol.url, timeout=30, addr_policy=False), "POST", "/api/generate",
                         {"model": "llama3.2:1b", "prompt": "hello", "stream": True})
    out = []
    t = threading.Thread(target=lambda: out.extend(s), daemon=True)
    t.start()
    assert wait_for(lambda: len(ol.requests) == 1)
    started = time.monotonic()
    s.abort()
    t.join(3)
    assert not t.is_alive() and time.monotonic() - started < 1, "the reader must see the flag within ABORT_POLL_S"
    assert out == []


def test_abortable_stream_silent_backend_hits_the_idle_limit(env):
    _, ol, _ = env
    ol.hang = 3.0
    s = httpx.AbortableStream(httpx.Http(ol.url, timeout=0.5, addr_policy=False), "POST", "/api/generate",
                              {"model": "llama3.2:1b", "prompt": "hello", "stream": True})
    started = time.monotonic()
    with pytest.raises(TimeoutError):
        list(s)
    assert time.monotonic() - started < 2.5, "the client's own timeout still bounds a silent backend"


def test_abortable_stream_abort_between_lines(env):
    _, ol, _ = env
    ol.chunk_delay = 0.2
    s = _stream(ol, "one two three four five six seven eight")
    got = []
    for ln in s:
        got.append(ln)
        s.abort()  # from the reading thread itself: the next read sees the end of the stream
    assert 1 <= len(got) < 9


def test_abortable_stream_http_error(env):
    _, ol, _ = env
    s = httpx.AbortableStream(httpx.Http(ol.url, timeout=30, addr_policy=False), "POST", "/api/nope", {})
    with pytest.raises(httpx.HttpError) as e:
        list(s)
    assert e.value.status == 404
