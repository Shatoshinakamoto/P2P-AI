"""Discovery suggest mode (p2pnode/discovery.py): shared protocol vectors, strict parsing, filters, ranking."""
import base64
import hashlib
import json
import os

import pytest
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

from p2pnode import discovery as d
from p2pnode.config import ConfigError

VEC = json.load(open(os.path.join(os.path.dirname(__file__), "..", "..", "..", "decentralized", "protocol", "vectors", "vectors.json")))
NOW = VEC["now"]


def test_shared_vectors():
    a, code = d.verify_advert(VEC["advert"], NOW)
    assert a is not None, code
    assert a.gateway_id == VEC["probe"]["gateway_id"]
    # our canonical form must reproduce the TypeScript bytes
    assert d.canon_json(d.parse_strict(VEC["advert"])) == VEC["advert"]
    p = VEC["probe"]
    assert d.verify_probe_reply(json.dumps(p).encode(), p["nonce"], a, p["ts"])
    assert not d.verify_probe_reply(json.dumps(dict(p, nonce="ff" * 16)).encode(), "ff" * 16, a, p["ts"])


def _mut(f):
    m = json.loads(VEC["advert"])
    f(m)
    return json.dumps(m)


@pytest.mark.parametrize("name,f,want", [
    ("tamper", lambda m: m.update(offers_public=True), "bad_signature"),
    ("wrong id", lambda m: m.update(gateway_id="0" * 40), "bad_id"),
    ("unknown field", lambda m: m.update(extra=1), "bad_shape"),
    ("bad node key", lambda m: m.update(node_public_key="zz"), "bad_shape"),
    ("bad node id", lambda m: m.update(node_gateway_id="a b"), "bad_shape"),
    ("bad enrollment", lambda m: m.update(enrollment="anyone"), "bad_enrollment"),
    ("http endpoint", lambda m: m["endpoints"].update(api="http://gw.example.org/"), "bad_endpoint"),
    ("private probe", lambda m: m["endpoints"].update(probe="https://127.0.0.1/"), "bad_endpoint"),
    ("hub url alone", lambda m: m.update(hub_url="https://gw.example.org:8443/"), "bad_shape"),
    ("hub key alone", lambda m: m.update(hub_public_key="22" * 32), "bad_shape"),
    ("no signature", lambda m: m.pop("sig"), "bad_signature"),
])
def test_refusals(name, f, want):
    a, code = d.verify_advert(_mut(f), NOW)
    assert a is None and code == want, name


def test_time_checks():
    assert d.verify_advert(VEC["advert"], 1800003600)[1] == "expired"
    assert d.verify_advert(VEC["advert"], 1800000000 - 500)[1] == "bad_time"
    assert d.verify_advert("not json", NOW)[1] == "bad_json"
    assert d.verify_advert("{" + '"a":1,' * 1000 + '"b":1}', NOW)[1] == "too_large"
    assert d.verify_advert('{"v":1,"v":1}', NOW)[1] == "bad_json"  # duplicate key
    assert d.verify_advert('{"seq":1.5}', NOW)[1] == "bad_json"  # float


@pytest.mark.parametrize("url,ok", [
    ("https://gw.example.org", True), ("http://gw.example.org", False), ("https://localhost", False),
    ("https://127.0.0.1", False), ("https://10.0.0.5", False), ("https://169.254.169.254", False),
    ("https://[2001:db8::1]", False), ("https://2130706433", False), ("https://u:p@gw.example.org", False),
    ("https://gw.example.org#x", False), ("https://x.internal", False), ("https://8.8.8.8", True),
])
def test_url_rules(url, ok):
    assert (d.valid_ad_url(url) is not None) == ok


def test_config_validation():
    base = {"discovery": "suggest", "discovery_directories": ["https://dir.example.org"], "discovery_probes": 5}
    d.validate_config(base)
    d.validate_config({**base, "discovery": "auto"})
    for bad in ({"discovery": "bogus"}, {"discovery_directories": []}, {"discovery_directories": ["http://x.org"]},
                {"discovery_probes": 0}, {"discovery_probes": True}, {"discovery_denylist": [""]}):
        with pytest.raises(d.DiscoveryConfigError):
            d.validate_config({**base, **bad})
    d.validate_config({"discovery": "off", "discovery_directories": "garbage"})


def test_select_gateway_hysteresis():
    r = [{"gateway_id": "a", "median_ms": 30.0}, {"gateway_id": "b", "median_ms": 100.0}, {"gateway_id": "c", "median_ms": 45.0}]
    assert d.select_gateway("", r)["gateway_id"] == "a"
    assert d.select_gateway("b", r)["gateway_id"] == "a"   # 70 ms and 70 % faster: switch
    assert d.select_gateway("c", r)["gateway_id"] == "c"   # only 15 ms: stay
    assert d.select_gateway("gone", r)["gateway_id"] == "a"
    assert d.select_gateway("a", []) is None


def _signed(key, seq, models=("m",), enrollment="open", region="eu"):
    pub = key.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
    gid = hashlib.sha256(pub).hexdigest()[:40]
    body = {"v": 1, "gateway_id": gid, "public_key": base64.b64encode(pub).decode(),
            "endpoints": {"api": "https://%s.example.org/" % gid[:6], "attach": "https://%s.example.org:8090/" % gid[:6], "probe": "https://%s.example.org/v1/probe" % gid[:6]},
            "seq": seq, "issued_at": NOW - 100, "expires_at": NOW + 3000, "node_gateway_id": "gw-1", "node_public_key": "11" * 32,
            "enrollment": enrollment, "offers_public": False, "hub_url": "", "hub_public_key": "",
            "summary": {"models": list(models), "nodes": {"private": 0, "trusted": 1, "public": 0}, "region": region}, "terms_url": "", "contact": ""}
    body["sig"] = base64.b64encode(key.sign(d.AD_SIG_PREFIX + d.canon_json({k: v for k, v in body.items() if k != "sig"}).encode())).decode()
    return gid, d.canon_json(body)


def test_discover_ranks_filters_and_probes(monkeypatch):
    fast, slow, closed = (Ed25519PrivateKey.generate() for _ in range(3))
    gf, tf = _signed(fast, 5)
    gs, ts = _signed(slow, 5)
    gc, tc = _signed(closed, 5, enrollment="closed")
    _, old = _signed(fast, 4)  # an older record for the same gateway must lose
    keys = {gf: fast, gs: slow}
    delay = {gf: 0.0, gs: 0.05}

    def fake_get(url, mx, allow_private=False, ctx=None, timeout=10.0):
        import time as t
        if url.endswith("/v1/adverts"):
            return json.dumps({"adverts": [tf, old, ts, tc, "garbage"]}).encode()
        gid = next(g for g in keys if url.startswith("https://%s.example.org" % g[:6]))
        nonce = url.split("nonce=")[1]
        t.sleep(delay[gid])
        sig = base64.b64encode(keys[gid].sign(("%s%s\n%d\n%s" % (d.PROBE_PREFIX, nonce, NOW, gid)).encode())).decode()
        return json.dumps({"gateway_id": gid, "nonce": nonce, "ts": NOW, "sig": sig}).encode()

    monkeypatch.setattr(d, "get_limited", fake_get)
    cfg = {"discovery": "suggest", "discovery_directories": ["https://dir.example.org"], "discovery_probes": 3}
    ranked, rejected = d.discover(cfg, now=lambda: NOW)
    assert [e["gateway_id"] for e in ranked] == [gf, gs]
    assert all(e["relays"] == [] for e in ranked)  # no reach in these adverts (ADR-026: relays only with reach)
    assert rejected[gc] == "enrollment closed (no token)"
    assert "garbage" not in json.dumps(rejected)
    ranked, rejected = d.discover({**cfg, "discovery_denylist": [gf]}, now=lambda: NOW)
    assert [e["gateway_id"] for e in ranked] == [gs] and rejected[gf] == "denylisted"
    ranked, _ = d.discover({**cfg, "discovery_allow_regions": ["us"]}, now=lambda: NOW)
    assert ranked == []
    assert d.discover({"discovery": "off"}, now=lambda: NOW)[1] == {"discovery": "off"}


def test_node_config_rejects_bad_discovery(tmp_path):
    from p2pnode import config
    p = tmp_path / "c.json"
    p.write_text(json.dumps({"gateway_url": "https://g.example.org", "gateway_id": "g", "gateway_public_key_hex": "00" * 32, "discovery": "auto"}))
    with pytest.raises(ConfigError):
        config.load(str(p))


def test_auto_config_rules():
    from p2pnode import config
    ok = {"node_name": "n", "discovery": "auto", "discovery_directories": ["https://dir.example.org"]}
    config.parse(json.dumps(ok))
    for bad in ({"gateway_url": "https://g.example.org"}, {"gateway_id": "g"}, {"enroll_token_file": "t"}, {"node_name": ""}):
        with pytest.raises(ConfigError):
            config.parse(json.dumps({**ok, **bad}))


def test_resolve_auto_picks_fastest_open(monkeypatch):
    cfg = {"discovery": "auto", "discovery_directories": ["https://dir.example.org"], "tls": {}}
    ent = lambda gid, ms, enr: {"gateway_id": gid, "attach": "https://%s.example.org/" % gid, "enrollment": enr, "median_ms": ms,
                                "node_gateway_id": "gw-" + gid, "node_public_key": "ab" * 32}
    monkeypatch.setattr(d, "discover", lambda *a, **k: ([ent("c", 5, "approval"), ent("o1", 40, "open"), ent("o2", 90, "open")], {}))
    out, pick = d.resolve_auto(cfg)
    assert pick["gateway_id"] == "o1" and out["gateway_url"] == "https://o1.example.org" and out["gateway_id"] == "gw-o1"
    assert out["gateway_public_key_hex"] == "ab" * 32 and cfg.get("gateway_url") is None
    monkeypatch.setattr(d, "discover", lambda *a, **k: ([ent("c", 5, "approval")], {}))
    with pytest.raises(d.AutoError):
        d.resolve_auto(cfg)
    with pytest.raises(d.AutoError):
        d.resolve_auto({**cfg, "discovery": "suggest"})


def test_reselect_auto_hysteresis(monkeypatch):
    cfg = {"discovery": "auto", "discovery_directories": ["https://dir.example.org"], "tls": {}}
    ent = lambda gid, ms: {"gateway_id": gid, "attach": "https://%s.example.org/" % gid, "enrollment": "open", "median_ms": ms,
                           "node_gateway_id": "gw-" + gid, "node_public_key": "ab" * 32}
    monkeypatch.setattr(d, "discover", lambda *a, **k: ([ent("fast", 10), ent("slow", 100)], {}))
    h = {}
    # round 1: "fast" answered once only, so the node stays; round 2: it answered twice in a row, so the node moves
    out, pick, changed = d.reselect_auto(cfg, "slow", history=h)
    assert not changed and pick["gateway_id"] == "slow"
    out, pick, changed = d.reselect_auto(cfg, "slow", history=h)
    assert changed and pick["gateway_id"] == "fast" and out["gateway_id"] == "gw-fast"
    out, pick, changed = d.reselect_auto(cfg, "fast", history=h)
    assert not changed and out is cfg
    out, pick, changed = d.reselect_auto(cfg, "gone", history=h)
    assert changed and pick["gateway_id"] == "fast"
    monkeypatch.setattr(d, "discover", lambda *a, **k: ([], {}))
    with pytest.raises(d.AutoError):
        d.reselect_auto(cfg, "fast", history=h)


def test_reselect_avoids_flapping_gateway(monkeypatch):
    cfg = {"discovery": "auto", "discovery_directories": ["https://dir.example.org"], "tls": {}}
    ent = lambda gid, ms: {"gateway_id": gid, "attach": "https://%s.example.org/" % gid, "enrollment": "open", "median_ms": ms,
                           "node_gateway_id": "gw-" + gid, "node_public_key": "ab" * 32}
    h = {}
    up = lambda *a, **k: ([ent("flaky", 5), ent("steady", 100)], {})
    down = lambda *a, **k: ([ent("steady", 100)], {"flaky": "probe failed"})
    # flaky answers, fails, answers, answers: the failure stays in the last 4 rounds, so the node does not move to it
    for f in (up, down, up, up):
        monkeypatch.setattr(d, "discover", f)
        _, pick, changed = d.reselect_auto(cfg, "steady", history=h)
        assert not changed and pick["gateway_id"] == "steady"
    assert h["flaky"] == "1011"
    # once the failure has aged out of the last 4 rounds it may win on latency
    monkeypatch.setattr(d, "discover", up)
    _, pick, changed = d.reselect_auto(cfg, "steady", history=h)
    assert not changed and h["flaky"] == "0111"
    _, pick, changed = d.reselect_auto(cfg, "steady", history=h)
    assert changed and pick["gateway_id"] == "flaky" and h["flaky"] == "1111"
    # current gateway gone: a proven gateway is preferred over a faster unproven newcomer
    h2 = {"steady": "1111"}
    monkeypatch.setattr(d, "discover", lambda *a, **k: ([ent("new", 5), ent("steady", 100)], {}))
    _, pick, changed = d.reselect_auto(cfg, "gone", history=h2)
    assert changed and pick["gateway_id"] == "steady"
    # first start (nothing proven yet): the fastest open gateway, as before
    _, pick, _ = d.reselect_auto(cfg, "", history={})
    assert pick["gateway_id"] == "new"


def test_history_is_bounded():
    h = {}
    for i in range(d.HISTORY_MAX_GATEWAYS + 10):
        d.record_round(h, [{"gateway_id": "g%d" % i}], {})
    assert len(h) == d.HISTORY_MAX_GATEWAYS and "g0" not in h
    for _ in range(9):
        d.record_round(h, [{"gateway_id": "g300"}], {"g301": "probe failed", "g302": "denylisted"})
    assert h["g300"] == "1111" and h["g301"] == "0000" and "g302" not in h


def test_watch_gateway_stops_node_on_better_gateway(monkeypatch):
    import threading
    from p2pnode import __main__ as m
    seen = []
    class FakeNode:
        stop = threading.Event()
        def shutdown(self): seen.append("shutdown"); self.stop.set()
    cfg = {"discovery": "auto"}
    results = iter([d.AutoError("down"), (cfg, {"gateway_id": "b", "median_ms": 5.0}, False), (cfg, {"gateway_id": "b", "median_ms": 5.0}, True)])
    def fake(base, current):
        r = next(results)
        if isinstance(r, Exception): raise r
        return r
    monkeypatch.setattr(d, "reselect_auto", fake)
    sw = threading.Event()
    m._watch_gateway(cfg, "a", FakeNode(), sw, every=0.01)
    assert sw.is_set() and seen == ["shutdown"]


def test_reach_vectors():
    """ADR-026 (2026-11-16): the relayed advert verifies; every refusal case fails with the reference error code."""
    a, code = d.verify_advert(VEC["advert_reach"], NOW)
    assert a is not None, code
    assert a.relays == ["https://relay.example.org/"] and a.rendezvous == ["https://hub.example.org/"]
    assert a.attach.endswith(".reach.p2p-ai.invalid:8090/")
    assert d.canon_json(d.parse_strict(VEC["advert_reach"])) == VEC["advert_reach"]
    assert len(VEC["advert_reach_refused"]) == 11
    for c in VEC["advert_reach_refused"]:
        got, code = d.verify_advert(c["text"], NOW)
        assert got is None and code == c["error"], (c["name"], code)
    plain, _ = d.verify_advert(VEC["advert"], NOW)
    assert list(plain.relays) == [] and list(plain.rendezvous) == []


def test_client_access_vectors():
    """ADR-028 client side: the listed-for-users record verifies; every refused client_access fails like the reference."""
    a, code = d.verify_advert(VEC["advert_client"], NOW)
    assert a is not None, code
    assert a.client_access["mode"] == "signup" and a.client_access["features"] == ["chat", "openai_api"]
    assert d.canon_json(d.parse_strict(VEC["advert_client"])) == VEC["advert_client"]
    assert len(VEC["advert_client_refused"]) == 14
    for c in VEC["advert_client_refused"]:
        got, code = d.verify_advert(c["text"], NOW)
        assert got is None and code == c["error"], (c["name"], code)
    plain, _ = d.verify_advert(VEC["advert"], NOW)
    assert plain.client_access is None


def test_offers_vectors():
    """ADR-037 P3c: the own-sandbox vector verifies with offers_sandbox; every refused offers case fails on shape."""
    a, code = d.verify_advert(VEC["advert_offers"], NOW)
    assert a is not None and a.offers_sandbox is True, code
    assert len(VEC["advert_offers_refused"]) == 5
    for c in VEC["advert_offers_refused"]:
        got, code = d.verify_advert(c["text"], NOW)
        assert got is None and code == c["error"], (c["name"], code)
    plain, _ = d.verify_advert(VEC["advert"], NOW)
    assert plain.offers_sandbox is False


def _signed_client(key, seq, client_access, enrollment="closed"):
    """A signed advert carrying client_access (ADR-028 client side); built like _signed."""
    pub = key.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
    gid = hashlib.sha256(pub).hexdigest()[:40]
    body = json.loads(_signed(key, seq, enrollment=enrollment)[1])
    del body["sig"]
    if client_access is not None:
        body["client_access"] = client_access
    body["sig"] = base64.b64encode(key.sign(d.AD_SIG_PREFIX + d.canon_json(body).encode())).decode()
    return gid, d.canon_json(body)


def test_discover_clients_lists_only_gateways_open_to_users(monkeypatch):
    """Only records with client_access are listed, whatever their node enrollment; fastest first; bad config refused."""
    ca = {"mode": "signup", "api_url": "https://api.example.org/", "signup_url": "https://api.example.org/signup",
          "features": ["chat", "openai_api"], "terms_url": "", "logs_prompts": False, "retention_days": 0}
    users, nodes_only, dead = (Ed25519PrivateKey.generate() for _ in range(3))
    gu, tu = _signed_client(users, 5, ca)                      # closed for nodes, open for users
    gn, tn = _signed_client(nodes_only, 5, None, "open")       # nodes only: not listed, not rejected
    gd, td = _signed_client(dead, 5, dict(ca, mode="key", signup_url=""))
    keys = {gu: users}

    def fake_get(url, mx, allow_private=False, ctx=None, timeout=10.0):
        if url.endswith("/v1/adverts"):
            return json.dumps({"adverts": [tu, tn, td]}).encode()
        gid = next((g for g in keys if url.startswith("https://%s.example.org" % g[:6])), None)
        if gid is None:
            raise OSError("down")
        nonce = url.split("nonce=")[1]
        sig = base64.b64encode(keys[gid].sign(("%s%s\n%d\n%s" % (d.PROBE_PREFIX, nonce, NOW, gid)).encode())).decode()
        return json.dumps({"gateway_id": gid, "nonce": nonce, "ts": NOW, "sig": sig}).encode()

    monkeypatch.setattr(d, "get_limited", fake_get)
    ranked, rejected = d.discover_clients(["https://dir.example.org"], probes=2, now=lambda: NOW)
    assert [e["gateway_id"] for e in ranked] == [gu]
    e = ranked[0]
    assert e["client_access"] == ca and e["nodes"] == {"private": 0, "trusted": 1, "public": 0} and e["contact"] == ""
    assert gn not in rejected and rejected[gd] == "probe failed"
    for bad in ([], ["http://dir.example.org"], ["https://10.0.0.1"], ["https://a.example.org"] * 5, "https://x.org"):
        with pytest.raises(d.DiscoveryConfigError):
            d.discover_clients(bad, now=lambda: NOW)
    for probes in (0, 6, True):
        with pytest.raises(d.DiscoveryConfigError):
            d.discover_clients(["https://dir.example.org"], probes=probes, now=lambda: NOW)
