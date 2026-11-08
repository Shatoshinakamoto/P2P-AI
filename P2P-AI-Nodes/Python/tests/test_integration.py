"""Integration tests: real Node against mock gateway + mock Ollama (and real Ollama when P2P_REAL_OLLAMA=1)."""
import json
import pathlib
import sys
import time

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).parent))
sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
from mocks import MockGateway, MockOllama, wait_for  # noqa: E402
from p2pnode import compression, config  # noqa: E402
from p2pnode.node import Node  # noqa: E402

D1, D2, D3 = "1" * 64, "2" * 64, "3" * 64


@pytest.fixture
def env(tmp_path):
    gw = MockGateway()
    ol = MockOllama({"llama3.2:1b": D1, "llama3.2:3b": D2, "qwen2.5:7b": D3, "random-model:1": "f" * 64})
    cfg = config.parse(json.dumps({
        "node_name": "t", "gateway_url": gw.url, "gateway_id": "gw-1", "gateway_public_key_hex": gw.pub.hex(),
        "identity_key_file": str(tmp_path / "k"), "ollama_url": ol.url, "status_listen": "",
        "hardware": {"cpu_cores": 4, "ram_gb": 16, "gpus": []}, "compress_min_bytes": 16,
        # real loadavg-based CPU sampling on a busy CI runner must not trip the overload policy (limit is exclusive; sample caps at 100)
        "max_cpu_util_pct": 100}))
    node = Node(cfg)
    yield gw, ol, node
    node.shutdown()
    gw.close()
    ol.close()


def cmd(i, t, **body):
    return {"command_id": i, "type": t, t: body}


def test_register_and_capabilities(env):
    gw, ol, n = env
    n.cycle()
    assert gw.auth_ok and gw.capabilities["peer_id"] == n.ident.peer_id
    assert gw.capabilities["max_loaded_models"] == 2 and gw.capabilities["recommended_models"] == ["llama3.1:8b", "llama3.2:3b"]
    assert len(gw.heartbeats) == 1


def test_gateway_identity_mismatch_refused(env):
    gw, ol, n = env
    gw.gateway_id_reply = "evil"
    with pytest.raises(RuntimeError):
        n.register()


def test_load_cap_and_unload(env):
    gw, ol, n = env
    n.cycle()
    gw.send(cmd("l1", "load_model", model={"name": "llama3.2:1b", "digest": D1}))
    gw.send(cmd("l2", "load_model", model={"name": "llama3.2:3b", "digest": D2}))
    gw.send(cmd("l3", "load_model", model={"name": "qwen2.5:7b", "digest": D3}))
    n.cycle()
    assert gw.results["l1"]["ok"] and gw.results["l2"]["ok"]
    assert not gw.results["l3"]["ok"] and gw.results["l3"]["error"]["message"] == "too_many_models"
    assert ol.loaded == {"llama3.2:1b", "llama3.2:3b"}
    gw.send(cmd("u1", "unload_model", digest=D1))
    n.cycle()
    assert gw.results["u1"]["ok"] and ol.loaded == {"llama3.2:3b"}


def test_model_not_allowed_by_allowlist(env):
    gw, ol, n = env
    n.cycle()
    gw.send(cmd("x", "load_model", model={"name": "random-model:1", "digest": "f" * 64}))
    n.cycle()
    assert gw.results["x"]["error"]["code"] == "permission_denied"
    assert not ol.loaded


def test_bad_envelopes_rejected(env):
    gw, ol, n = env
    n.cycle()
    c = cmd("e1", "health_check")
    gw.send(c, expires=1)  # expired
    gw.send(cmd("e2", "health_check"), gateway_id="other")
    from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
    gw.send(cmd("e3", "health_check"), key=Ed25519PrivateKey.generate())
    n.cycle()
    assert all(not gw.results[k]["ok"] for k in ("e1", "e2", "e3"))
    gw.send(cmd("ok", "health_check"))
    n.cycle()
    assert gw.results["ok"]["ok"]
    env_ok = gw.envelope(cmd("r", "health_check"))
    gw.queue += [env_ok, env_ok]
    n.cycle()
    assert gw.results["r"]["error"]["code"] == "replay"


def test_unknown_command_rejected(env):
    gw, ol, n = env
    n.cycle()
    gw.send({"command_id": "sh", "type": "exec_shell", "exec_shell": {"cmd": "calc"}})
    n.cycle()
    assert gw.results["sh"]["error"]["code"] == "invalid_argument"


def test_inference_stream_compression_files(env):
    gw, ol, n = env
    n.cycle()
    ol.loaded.add("llama3.2:1b")
    prompt = "hello world " * 10
    body = dict(job_id="j1", model_digest=D1, prompt_gzip_b64=compression.compress_b64(prompt.encode()),
                options={"max_tokens": 5, "temperature": 0.1, "context_tokens": 512},
                files=[{"name": "f.txt", "gzip_b64": compression.compress_b64(b"FILEBODY"), "sha256": compression.sha256_hex(b"FILEBODY")}])
    gw.send(cmd("r1", "run_inference", **body))
    n.cycle()
    assert wait_for(lambda: any(e["type"] == "completed" for e in gw.events.get("j1", [])))
    ev = gw.events["j1"]
    assert ev[0]["type"] == "queued"
    done = ev[-1]
    text = "".join(e.get("token", "") for e in ev)
    assert "FILEBODY" in text and "hello" in text
    assert compression.decompress_b64(done["result_gzip_b64"], 1 << 20).decode() == text
    assert done["result_sha256"] == compression.sha256_hex(text.encode())
    path, sent = [r for r in ol.requests if r[0] == "/api/generate" and r[1].get("prompt")][0]
    assert sent["options"] == {"num_predict": 5, "temperature": 0.1, "num_ctx": 512}


def test_inference_tool_calls_and_chat(env):
    gw, ol, n = env
    n.cycle()
    ol.loaded.add("llama3.2:1b")
    tools = [{"type": "function", "function": {"name": "get_weather", "parameters": {}}}]
    gw.send(cmd("t1", "run_inference", job_id="jt", model_digest=D1, prompt="", messages=[{"role": "user", "content": "w?"}], tools=tools))
    gw.send(cmd("t2", "run_inference", job_id="jc", model_digest=D1, prompt="", messages=[{"role": "user", "content": "hi"}]))
    n.cycle()
    assert wait_for(lambda: all(any(e["type"] == "completed" for e in gw.events.get(j, [])) for j in ("jt", "jc")))
    calls = [e for e in gw.events["jt"] if e.get("tool_calls")]
    assert calls[0]["tool_calls"][0]["function"]["name"] == "get_weather"
    assert "".join(e.get("token", "") for e in gw.events["jc"]) == "hi there"


def test_inference_policy_and_errors(env):
    gw, ol, n = env
    n.cycle()
    gw.send(cmd("n1", "run_inference", job_id="jn", model_digest=D1, prompt="x"))  # not loaded
    n.cycle()
    ol.loaded.add("llama3.2:1b")
    gw.send(cmd("n2", "run_inference", job_id="jctx", model_digest=D1, prompt="x", options={"context_tokens": 10**6}))
    gw.send(cmd("n3", "run_inference", job_id="jbomb", model_digest=D1, prompt_gzip_b64=compression.compress_b64(b"\0" * 20_000_000)))
    n.cycle()
    assert gw.results["n1"]["error"]["message"] == "not_loaded"
    assert gw.results["n2"]["error"]["message"] == "context_too_large"
    assert wait_for(lambda: any(e["type"] == "error" for e in gw.events.get("jbomb", [])))
    assert gw.events["jbomb"][-1]["error"]["code"] == "invalid_argument"


def test_rate_limit_and_cancel(env):
    gw, ol, n = env
    n.cfg["max_concurrent_jobs"] = 1
    n.executor.cfg["max_concurrent_jobs"] = 1
    n.cycle()
    assert n.executor.admit("a") is None
    assert n.executor.admit("b") == "resource_exhausted"
    n.executor.cancel("a")
    n.executor.active.pop("a")
    assert n.executor.admit("c") is None


def test_reconcile_enforces_cap_and_heartbeat_status(env):
    gw, ol, n = env
    ol.loaded.update({"llama3.2:1b", "llama3.2:3b", "qwen2.5:7b"})
    n.cycle()
    assert len(ol.loaded) <= 2
    ol.loaded.discard  # noqa
    assert "active_jobs" in gw.heartbeats[0]["status"]


def test_reregister_on_401(env):
    gw, ol, n = env
    n.cycle()
    gw.token = "changed"
    with pytest.raises(Exception):
        n.cycle()
    assert not n.registered
    n.cycle()
    assert n.registered


def test_run_once_exit_codes(env, tmp_path):
    gw, ol, n = env
    assert n.run(once=True) == 0
    gw.close()
    n2 = Node(n.cfg)
    assert n2.run(once=True) == 1


@pytest.mark.skipif(not __import__("os").environ.get("P2P_REAL_OLLAMA"), reason="set P2P_REAL_OLLAMA=1 with Ollama running")
def test_real_ollama_tags():
    from p2pnode.ollama import OllamaClient
    c = OllamaClient("http://127.0.0.1:11434")
    assert c.alive()
    for t in c.tags():
        assert len(t["digest"]) == 64


def test_auto_load_recovers_after_ollama_restart(env):
    """With auto_load on, a node whose Ollama lost its loaded models (restart) loads the
    first allowed, installed model again; it never pulls and never loads a non-allowed model."""
    gw, ol, n = env
    n.cfg["auto_load"] = True
    n.cfg["allowed_models"] = ["not-installed:1", "llama3.2:3b"]
    ol.loaded.clear()  # simulates the provider Ollama restarting
    n.cycle()
    assert wait_for(lambda: "llama3.2:3b" in ol.loaded)
    assert ol.loaded == {"llama3.2:3b"}
    assert not any(p == "/api/pull" for p, _ in ol.requests)


def test_auto_load_off_by_default(env):
    gw, ol, n = env
    assert n.cfg["auto_load"] is False
    ol.loaded.clear()
    n.cycle()
    assert not ol.loaded


def test_auto_load_skipped_without_model_slots(env):
    gw, ol, n = env
    n.cfg.update({"auto_load": True, "max_loaded_models": 0, "allowed_models": ["llama3.2:1b"]})
    ol.loaded.clear()
    n.cycle()
    time.sleep(0.2)  # a wrongly started background load would have finished by now
    assert not ol.loaded


def test_auto_load_config_must_be_bool():
    with pytest.raises(config.ConfigError):
        config.parse(json.dumps({"node_name": "t", "gateway_url": "http://x", "gateway_id": "g",
                                 "gateway_public_key_hex": "00" * 32, "auto_load": "yes"}))


def test_enroll_token_file(tmp_path):
    """enroll_token_file is read from its own file; malformed or missing files fail closed."""
    assert config.read_enroll_token("") == ""
    good = tmp_path / "tok"
    good.write_text("  enroll-token-0123456789\n", encoding="ascii")
    assert config.read_enroll_token(str(good)) == "enroll-token-0123456789"
    for bad in ("short", "enroll token 0123456789", "enroll-token-0123\r\nX-Evil: 1"):
        p = tmp_path / "bad"
        p.write_text(bad, encoding="ascii")
        with pytest.raises(config.ConfigError):
            config.read_enroll_token(str(p))
    with pytest.raises(config.ConfigError):
        config.read_enroll_token(str(tmp_path / "missing"))


def test_hello_carries_enroll_token(env, tmp_path):
    gw, ol, n = env
    tok = tmp_path / "tok"
    tok.write_text("enroll-token-0123456789", encoding="ascii")
    cfg = dict(n.cfg, enroll_token_file=str(tok), identity_key_file=str(tmp_path / "k2"))
    n2 = Node(cfg, ol)
    seen = []
    orig = n2.gw.json

    def spy(method, path, obj=None, headers=None):
        if path == "/v1/node/hello":
            seen.append(dict(headers or {}))
        return orig(method, path, obj, headers)

    n2.gw.json = spy
    n2.register()
    assert seen == [{"Authorization": "Bearer enroll-token-0123456789"}]


def test_platform_file_vectors(env, tmp_path):
    """platform_file (NODE-SPEC section 10): the shared vectors are accepted or refused exactly
    like every other node; a valid record is sent as "platform" in capabilities. Security: oversized
    and malformed files fail closed at start-up (CWE-20, CWE-770)."""
    gw, ol, n = env
    vec = json.loads((pathlib.Path(__file__).parents[2] / "spec" / "vectors.json").read_text())["platform_file"]
    assert vec
    for i, c in enumerate(vec):
        p = tmp_path / f"p{i}.json"
        p.write_text(c["content"], encoding="utf-8")
        if c["ok"]:
            assert isinstance(config.read_platform(str(p)), dict), c["name"]
        else:
            with pytest.raises(config.ConfigError):
                config.read_platform(str(p))
    assert config.read_platform("") is None
    with pytest.raises(config.ConfigError):
        config.read_platform(str(tmp_path / "missing"))
    tf = tmp_path / "true.json"
    tf.write_text('{"capabilities_version": true}', encoding="utf-8")
    with pytest.raises(config.ConfigError):
        config.read_platform(str(tf))  # bool must not pass as 1
    assert "platform" not in n.capabilities()
    n2 = Node(dict(n.cfg, platform_file=str(tmp_path / "p0.json"), identity_key_file=str(tmp_path / "k3")), ol)
    assert n2.capabilities()["platform"]["capabilities_version"] == 1
    with pytest.raises(config.ConfigError):
        Node(dict(n.cfg, platform_file=str(tmp_path / "p2.json"), identity_key_file=str(tmp_path / "k4")), ol)
